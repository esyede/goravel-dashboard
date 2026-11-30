package feature

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type KYCTestSuite struct {
	suite.Suite
	tests.TestCase
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	kyc       *services.KYCService
}

func TestKYCTestSuite(t *testing.T) {
	suite.Run(t, new(KYCTestSuite))
}

func (s *KYCTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.adminAuth = services.NewAdminAuthService()
	s.kyc = services.NewKYCService()
	services.KYCDir = s.T().TempDir() // never mix test files with storage/app/kyc
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureKYC): "true"}))
}

// A member uploads the ID document and the selfie; the files are stored encrypted,
// the submission is pending and logged, and they cannot submit again.
func (s *KYCTestSuite) TestMemberSubmitsIDAndSelfie() {
	budi := s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	page := s.content(s.get(cookie, "/settings/kyc"))
	s.Contains(page, `data-kyc-status="none"`)
	s.Contains(page, `name="document"`)
	s.Contains(page, `name="selfie"`)

	res := s.submit(cookie, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()})
	res.AssertFound()

	row := s.kyc.Latest(budi)
	s.Require().NotNil(row)
	s.Equal(models.KYCPending, row.Status)

	sealed, err := os.ReadFile(filepath.Join(services.KYCDir, row.DocumentFile))
	s.Nil(err)
	s.False(bytes.HasPrefix(sealed, []byte("\x89PNG")), "stored files are encrypted")

	logged, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "kyc.submitted").Count()
	s.Nil(err)
	s.Equal(int64(1), logged)

	after := s.content(s.get(cookie, "/settings/kyc"))
	s.Contains(after, `data-kyc-status="pending"`)
	s.NotContains(after, `name="document"`)

	// A second submission while pending is refused.
	s.submit(cookie, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	count, err := facades.Orm().Query().Model(&models.KycSubmission{}).Where("user_id", budi.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

// Missing files and non-images are rejected with a 422 and nothing stored.
func (s *KYCTestSuite) TestUploadsAreValidated() {
	budi := s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	missing := s.submit(cookie, map[string][]byte{"document": pngBytes()})
	missing.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.content(missing), "Choose a file.")

	text := s.submit(cookie, map[string][]byte{"document": []byte("not an image"), "selfie": pngBytes()})
	text.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.content(text), "Use a JPG, PNG or WebP image.")

	s.Nil(s.kyc.Latest(budi))
}

// Approval is manual in the admin panel: the queue lists pending
// submissions, the photos are served decrypted to admins only, and the
// member is notified.
func (s *KYCTestSuite) TestAdminApprovesByHand() {
	budi := s.user("Budi", "budi@example.com")
	member := s.login("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	row := s.kyc.Latest(budi)

	s.admin("Root", "admin@saas.test")
	admin := s.adminLogin("admin@saas.test")

	dashboard := s.content(s.get(admin, "/admin/dashboard"))
	s.Contains(dashboard, `data-kyc-pending="1"`)

	queue := s.content(s.get(admin, "/admin/kyc"))
	s.Contains(queue, fmt.Sprintf(`data-kyc="%d"`, row.ID))
	s.Contains(queue, "budi@example.com")

	file := s.get(admin, fmt.Sprintf("/admin/kyc/%d/files/document", row.ID))
	file.AssertOk()
	body, err := file.Content()
	s.Nil(err)
	s.True(strings.HasPrefix(body, "\x89PNG"))
	s.Equal("no-store", file.Headers().Get("Cache-Control"))

	// Members never reach the files.
	s.get(member, fmt.Sprintf("/admin/kyc/%d/files/document", row.ID)).AssertFound()

	s.post(admin, fmt.Sprintf("/admin/kyc/%d/approve", row.ID), "").AssertFound()
	s.Equal(models.KYCApproved, s.kyc.Latest(budi).Status)

	notified, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", budi.ID).Where("type", "kyc.approved").Count()
	s.Nil(err)
	s.Equal(int64(1), notified)
	s.Contains(s.content(s.get(member, "/settings/kyc")), `data-kyc-status="approved"`)

	// Reviewed once: a second decision is refused.
	s.post(admin, fmt.Sprintf("/admin/kyc/%d/reject", row.ID), "reason=late").AssertFound()
	s.Equal(models.KYCApproved, s.kyc.Latest(budi).Status)

	// The users list shows and filters the status.
	users := s.content(s.get(admin, "/admin/users?kyc=approved"))
	s.Contains(users, `data-total="1"`)
	s.Contains(users, `data-user-kyc="approved"`)
}

// A rejection needs a reason, which the member sees; they can then submit again.
func (s *KYCTestSuite) TestRejectWithReasonAllowsResubmission() {
	budi := s.user("Budi", "budi@example.com")
	member := s.login("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	row := s.kyc.Latest(budi)

	s.admin("Root", "admin@saas.test")
	admin := s.adminLogin("admin@saas.test")

	s.post(admin, fmt.Sprintf("/admin/kyc/%d/reject", row.ID), "reason=").AssertFound()
	s.Equal(models.KYCPending, s.kyc.Latest(budi).Status)

	s.post(admin, fmt.Sprintf("/admin/kyc/%d/reject", row.ID), "reason=ID+is+blurry").AssertFound()
	s.Equal(models.KYCRejected, s.kyc.Latest(budi).Status)

	page := s.content(s.get(member, "/settings/kyc"))
	s.Contains(page, `data-kyc-status="rejected"`)
	s.Contains(page, "ID is blurry")
	s.Contains(page, `name="document"`)

	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	s.Equal(models.KYCPending, s.kyc.Latest(budi).Status)
}

// Deleting the account removes the encrypted files too.
func (s *KYCTestSuite) TestAccountDeletionRemovesFiles() {
	budi := s.user("Budi", "budi@example.com")
	member := s.login("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	row := s.kyc.Latest(budi)

	s.Nil(services.NewUserService().Delete(budi))

	_, err := os.Stat(filepath.Join(services.KYCDir, row.DocumentFile))
	s.True(os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(services.KYCDir, row.SelfieFile))
	s.True(os.IsNotExist(err))
}

func pngBytes() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)

	return buf.Bytes()
}

func (s *KYCTestSuite) submit(cookie *http.Cookie, files map[string][]byte) testinghttp.Response {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for field, data := range files {
		part, err := writer.CreateFormFile(field, field+".png")
		s.Nil(err)
		_, err = part.Write(data)
		s.Nil(err)
	}
	s.Nil(writer.Close())

	res, err := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", writer.FormDataContentType()).
		Post("/settings/kyc", &body)
	s.Nil(err)

	return res
}

func (s *KYCTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *KYCTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *KYCTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.cookie(res)
}

func (s *KYCTestSuite) adminLogin(email string) *http.Cookie {
	raw, err := s.adminAuth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.cookie(res)
}

func (s *KYCTestSuite) cookie(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}
	s.FailNow("session cookie missing")

	return nil
}

func (s *KYCTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *KYCTestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *KYCTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return body
}

// While KYC is on, member pages remind an unverified member to verify (and a
// rejected one to resubmit); it disappears once something is under review,
// and never shows while the feature is off.
func (s *KYCTestSuite) TestMemberPagesRemindToVerify() {
	budi := s.user("Budi", "budi@example.com")
	member := s.login("budi@example.com")

	profile := s.content(s.get(member, "/settings/profile"))
	s.Contains(profile, `data-kyc-banner="none"`)
	s.Contains(profile, `href="/settings/kyc"`)
	s.NotContains(s.content(s.get(member, "/settings/kyc")), "data-kyc-banner")

	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureKYC): "false"}))
	s.NotContains(s.content(s.get(member, "/settings/profile")), "data-kyc-banner")
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureKYC): "true"}))

	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	s.NotContains(s.content(s.get(member, "/settings/profile")), "data-kyc-banner")

	s.admin("Root", "admin@saas.test")
	admin := s.adminLogin("admin@saas.test")
	s.post(admin, fmt.Sprintf("/admin/kyc/%d/reject", s.kyc.Latest(budi).ID), "reason=blurry").AssertFound()
	s.Contains(s.content(s.get(member, "/settings/profile")), `data-kyc-banner="rejected"`)
}
