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
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type KYCTestSuite struct {
	tests.FeatureSuite
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	kyc       *services.KYCService
	kycDir    string
}

func TestKYCTestSuite(t *testing.T) {
	suite.Run(t, new(KYCTestSuite))
}

func (s *KYCTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.adminAuth = services.NewAdminAuthService()
	s.kyc = services.NewKYCService()
	s.kycDir = filepath.Join(s.TempUploadDisk(), services.KYCFolder)
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureKYC): "true"}))
}

// A member uploads the ID document and the selfie; the files are stored encrypted,
// the submission is pending and logged, and they cannot submit again.
func (s *KYCTestSuite) TestMemberSubmitsIDAndSelfie() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

	page := s.Content(s.Get(cookie, "/settings/kyc"))
	s.Contains(page, `data-kyc-status="none"`)
	s.Contains(page, `name="document"`)
	s.Contains(page, `name="selfie"`)

	res := s.submit(cookie, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()})
	res.AssertFound()

	row := s.kyc.Latest(budi)
	s.Require().NotNil(row)
	s.Equal(models.KYCPending, row.Status)

	sealed, err := os.ReadFile(filepath.Join(s.kycDir, row.DocumentFile))
	s.Nil(err)
	s.False(bytes.HasPrefix(sealed, []byte("\x89PNG")), "stored files are encrypted")

	logged, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "kyc.submitted").Count()
	s.Nil(err)
	s.Equal(int64(1), logged)

	after := s.Content(s.Get(cookie, "/settings/kyc"))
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
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

	missing := s.submit(cookie, map[string][]byte{"document": pngBytes()})
	missing.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.Content(missing), "Choose a file.")

	text := s.submit(cookie, map[string][]byte{"document": []byte("not an image"), "selfie": pngBytes()})
	text.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.Content(text), "Use a JPG, PNG or WebP image.")

	s.Nil(s.kyc.Latest(budi))
}

// Approval is manual in the admin panel: the queue lists pending
// submissions, the photos are served decrypted to admins only, and the
// member is notified.
func (s *KYCTestSuite) TestAdminApprovesByHand() {
	budi := s.User("Budi", "budi@example.com")
	member := s.MemberLogin("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	row := s.kyc.Latest(budi)

	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	dashboard := s.Content(s.Get(admin, "/admin/dashboard"))
	s.Contains(dashboard, `data-kyc-pending="1"`)

	queue := s.Content(s.Get(admin, "/admin/kyc"))
	s.Contains(queue, fmt.Sprintf(`data-kyc="%d"`, row.ID))
	s.Contains(queue, "budi@example.com")
	s.Contains(queue, "data-kyc-approve")
	s.Contains(queue, "data-kyc-reject")
	s.Contains(queue, `id="detail-kyc-modal"`)
	s.Contains(queue, "The ID photo is blurry or unreadable. Please take it again.")

	file := s.Get(admin, fmt.Sprintf("/admin/kyc/%d/files/document", row.ID))
	file.AssertOk()
	body, err := file.Content()
	s.Nil(err)
	s.True(strings.HasPrefix(body, "\x89PNG"))
	s.Equal("no-store", file.Headers().Get("Cache-Control"))
	var viewed models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.kyc_file_viewed").FirstOrFail(&viewed))
	s.Equal("admin", viewed.ActorType)
	s.Equal("kyc", viewed.SubjectType)
	s.Equal(row.ID, *viewed.SubjectID)
	s.JSONEq(`{"file":"document"}`, string(viewed.Properties))

	// Members never reach the files.
	s.Get(member, fmt.Sprintf("/admin/kyc/%d/files/document", row.ID)).AssertFound()

	s.PostForm(admin, fmt.Sprintf("/admin/kyc/%d/approve", row.ID), "").AssertFound()
	s.Equal(models.KYCApproved, s.kyc.Latest(budi).Status)

	notified, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", budi.ID).Where("type", "kyc.approved").Count()
	s.Nil(err)
	s.Equal(int64(1), notified)
	s.Contains(s.Content(s.Get(member, "/settings/kyc")), `data-kyc-status="approved"`)

	// Reviewed once: a second decision is refused.
	s.PostForm(admin, fmt.Sprintf("/admin/kyc/%d/reject", row.ID), "reason=late").AssertFound()
	s.Equal(models.KYCApproved, s.kyc.Latest(budi).Status)

	// Even from a copy loaded before the approval (two admins at once).
	var root models.Admin
	s.Nil(facades.Orm().Query().Where("email", "admin@saas.test").FirstOrFail(&root))
	s.ErrorIs(s.kyc.Reject(&root, row, "stale"), services.ErrKYCNotPending)
	s.Equal(models.KYCApproved, s.kyc.Latest(budi).Status)
	rejected, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", budi.ID).Where("type", "kyc.rejected").Count()
	s.Nil(err)
	s.Zero(rejected)

	// The users list shows and filters the status.
	users := s.Content(s.Get(admin, "/admin/users?kyc=approved"))
	s.Contains(users, `data-total="1"`)
	s.Contains(users, `data-user-kyc="approved"`)
}

// A rejection needs a reason, which the member sees; they can then submit again.
// The dialog returns to the list it was opened on.
func (s *KYCTestSuite) TestRejectWithReasonAllowsResubmission() {
	budi := s.User("Budi", "budi@example.com")
	member := s.MemberLogin("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	row := s.kyc.Latest(budi)

	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	blank := s.rejectFrom(admin, "http://localhost/admin/kyc?status=all", row.ID, "reason=other&other_reason=+")
	blank.AssertFound()
	s.Equal("/admin/kyc?status=all", blank.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(admin, "/admin/kyc?status=all")), flashed("admin.kyc.reason_required"))
	s.Equal(models.KYCPending, s.kyc.Latest(budi).Status)

	other := s.PostForm(admin, fmt.Sprintf("/admin/kyc/%d/reject", row.ID), "reason=other&other_reason=ID+is+blurry")
	other.AssertFound()
	s.Equal("/admin/kyc", other.Headers().Get("Location"))
	s.Equal(models.KYCRejected, s.kyc.Latest(budi).Status)
	notified, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", budi.ID).Where("type", "kyc.rejected").Count()
	s.Nil(err)
	s.Equal(int64(1), notified)

	page := s.Content(s.Get(member, "/settings/kyc"))
	s.Contains(page, `data-kyc-status="rejected"`)
	s.Contains(page, "ID is blurry")
	s.Contains(page, `name="document"`)

	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	s.Equal(models.KYCPending, s.kyc.Latest(budi).Status)
}

// The reject dialog offers the reasons admins set on the KYC feature
// instead of the standard list.
func (s *KYCTestSuite) TestRejectDialogListsReasonsSetByAdmins() {
	budi := s.User("Budi", "budi@example.com")
	member := s.MemberLogin("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	s.Equal("admin.settings.errors.too_long", services.NewSettingsService().Update(map[string]string{"kyc.rejection_reasons": strings.Repeat("x", 4001)})["kyc.rejection_reasons"])
	s.Empty(services.NewSettingsService().Update(map[string]string{"kyc.rejection_reasons": "Too dark\n\nWrong document"}))

	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	queue := s.Content(s.Get(admin, "/admin/kyc"))
	s.Contains(queue, `value="Too dark"`)
	s.Contains(queue, `value="Wrong document"`)
	s.NotContains(queue, "The ID photo is blurry")

	row := s.kyc.Latest(budi)
	s.PostForm(admin, fmt.Sprintf("/admin/kyc/%d/reject", row.ID), "reason=Too+dark").AssertFound()
	row = s.kyc.Latest(budi)
	s.Equal(models.KYCRejected, row.Status)
	s.Require().NotNil(row.RejectionReason)
	s.Equal("Too dark", *row.RejectionReason)
}

// Deleting the account removes the encrypted files too.
func (s *KYCTestSuite) TestAccountDeletionRemovesFiles() {
	budi := s.User("Budi", "budi@example.com")
	member := s.MemberLogin("budi@example.com")
	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	row := s.kyc.Latest(budi)

	s.Nil(services.NewUserService().Delete(budi))

	_, err := os.Stat(filepath.Join(s.kycDir, row.DocumentFile))
	s.True(os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(s.kycDir, row.SelfieFile))
	s.True(os.IsNotExist(err))
}

func pngBytes() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)

	return buf.Bytes()
}

// rejectFrom rejects from the list page referer.
func (s *KYCTestSuite) rejectFrom(cookie *http.Cookie, referer string, id uint, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", "application/x-www-form-urlencoded").
		WithHeader("Referer", referer).Post(fmt.Sprintf("/admin/kyc/%d/reject", id), strings.NewReader(form))
	s.Require().Nil(err)

	return res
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

// While KYC is on, member pages remind an unverified member to verify (and a
// rejected one to resubmit); it disappears once something is under review,
// and never shows while the feature is off.
func (s *KYCTestSuite) TestMemberPagesRemindToVerify() {
	budi := s.User("Budi", "budi@example.com")
	member := s.MemberLogin("budi@example.com")

	profile := s.Content(s.Get(member, "/settings/profile"))
	s.Contains(profile, `data-kyc-banner="none"`)
	s.Contains(profile, `href="/settings/kyc"`)
	s.NotContains(s.Content(s.Get(member, "/settings/kyc")), "data-kyc-banner")

	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureKYC): "false"}))
	s.NotContains(s.Content(s.Get(member, "/settings/profile")), "data-kyc-banner")
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureKYC): "true"}))

	s.submit(member, map[string][]byte{"document": pngBytes(), "selfie": pngBytes()}).AssertFound()
	s.NotContains(s.Content(s.Get(member, "/settings/profile")), "data-kyc-banner")

	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.PostForm(admin, fmt.Sprintf("/admin/kyc/%d/reject", s.kyc.Latest(budi).ID), "reason=blurry").AssertFound()
	s.Contains(s.Content(s.Get(member, "/settings/profile")), `data-kyc-banner="rejected"`)
}
