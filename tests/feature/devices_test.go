package feature

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

const (
	uaMacChrome  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"
	uaWinFirefox = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:127.0) Gecko/20100101 Firefox/127.0"
	uaIPhone     = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1"
)

type DevicesTestSuite struct {
	tests.FeatureSuite
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	settings  *services.SettingsService
}

func TestDevicesTestSuite(t *testing.T) {
	suite.Run(t, new(DevicesTestSuite))
}

func (s *DevicesTestSuite) SetupTest() {
	s.TruncateAllTables()
	services.ForgetSettingsCache()
	s.auth = services.NewAuthService()
	s.adminAuth = services.NewAdminAuthService()
	s.settings = services.NewSettingsService()
}

func (s *DevicesTestSuite) TestUserAgentParsing() {
	for ua, want := range map[string]string{
		uaMacChrome: "Chrome|macOS", uaWinFirefox: "Firefox|Windows", uaIPhone: "Safari|iPhone",
		"Mozilla/5.0 (Windows NT 10.0) Chrome/126.0 Safari/537.36 Edg/126.0": "Edge|Windows",
		"curl/8.6.0": "curl|Unknown", "": "Unknown|Unknown",
	} {
		s.Equal(want, s.fingerprint(ua), ua)
	}
}

// Sign-ins become devices; only a new kind of device on an account that
// already had one alerts (email + notification), never the first sign-in.
func (s *DevicesTestSuite) TestSignInsAreRecordedAndNewKindsAlert() {
	budi := s.User("Budi", "budi@example.com")

	s.login("budi@example.com", uaMacChrome)
	s.login("budi@example.com", uaMacChrome)
	s.Equal(int64(0), s.alerts(budi))
	s.Equal(int64(2), s.activeDevices(budi))

	s.login("budi@example.com", uaWinFirefox)
	s.Equal(int64(1), s.alerts(budi))

	// The email carries the device and the one-time link.
	subject, body, err := services.NewMailService().Render("auth.new_device", "en", map[string]string{
		"device": "Firefox · Windows", "ip": "203.0.113.9", "time": "2026-11-30 10:00 UTC", "link": "https://app.test/devices/revoke/abc",
	})
	s.Nil(err)
	s.Contains(subject, "Firefox · Windows")
	s.Contains(body, "https://app.test/devices/revoke/abc")
	s.Contains(body, "203.0.113.9")
}

// The devices page lists this device first; signing another one out ends
// that session on its next request.
func (s *DevicesTestSuite) TestRevokeEndsTheOtherSession() {
	budi := s.User("Budi", "budi@example.com")
	laptop := s.login("budi@example.com", uaMacChrome)
	phone := s.login("budi@example.com", uaIPhone)

	page := s.Content(s.get(laptop, uaMacChrome, "/settings/devices"))
	s.Contains(page, "Chrome · macOS")
	s.Contains(page, "Safari · iPhone")
	s.Regexp(`data-current="true"[\s\S]*Chrome · macOS`, page)

	var phoneRow models.UserDevice
	s.Nil(facades.Orm().Query().Where("user_id", budi.ID).Where("os", "iPhone").First(&phoneRow))
	s.del(laptop, uaMacChrome, fmt.Sprintf("/settings/devices/%d", phoneRow.ID)).AssertFound()

	ended := s.get(phone, uaIPhone, "/settings/profile")
	ended.AssertFound()
	s.Equal("/login", ended.Headers().Get("Location"))
	s.get(laptop, uaMacChrome, "/settings/profile").AssertOk()

	// This device cannot be revoked from the list.
	var laptopRow models.UserDevice
	s.Nil(facades.Orm().Query().Where("user_id", budi.ID).Where("os", "macOS").WhereNull("revoked_at").First(&laptopRow))
	s.del(laptop, uaMacChrome, fmt.Sprintf("/settings/devices/%d", laptopRow.ID)).AssertFound()
	s.get(laptop, uaMacChrome, "/settings/profile").AssertOk()
}

func (s *DevicesTestSuite) TestSignOutOthersAndLogout() {
	budi := s.User("Budi", "budi@example.com")
	laptop := s.login("budi@example.com", uaMacChrome)
	phone := s.login("budi@example.com", uaIPhone)
	other := s.login("budi@example.com", uaWinFirefox)

	s.post(laptop, uaMacChrome, "/settings/devices/sign-out-others").AssertFound()
	s.Equal(int64(1), s.activeDevices(budi))
	s.get(phone, uaIPhone, "/settings/profile").AssertFound()
	s.get(other, uaWinFirefox, "/settings/profile").AssertFound()

	s.post(laptop, uaMacChrome, "/logout").AssertFound()
	s.Equal(int64(0), s.activeDevices(budi))
}

// The email link shows a confirmation on GET (scanners) and signs the
// device out on POST, once.
func (s *DevicesTestSuite) TestEmailLinkSignsTheDeviceOut() {
	budi := s.User("Budi", "budi@example.com")
	s.login("budi@example.com", uaMacChrome)
	intruder := s.login("budi@example.com", uaWinFirefox)
	var row models.UserDevice
	s.Nil(facades.Orm().Query().Where("user_id", budi.ID).Where("os", "Windows").First(&row))
	raw, err := services.NewDeviceService().IssueRevokeToken(&row)
	s.Nil(err)
	path := "/devices/revoke/" + raw

	confirm := s.Content(s.get(nil, uaMacChrome, path))
	s.Contains(confirm, "Firefox · Windows")
	s.get(intruder, uaWinFirefox, "/settings/profile").AssertOk()

	s.post(nil, uaMacChrome, path).AssertFound()
	s.get(intruder, uaWinFirefox, "/settings/profile").AssertFound()
	s.Equal(int64(1), s.activeDevices(budi))

	s.Contains(s.Content(s.get(nil, uaMacChrome, path)), "already used")
}

// The links share no bucket: requests for other links (or a scanner
// prefetching one) never use up the owner's link.
func (s *DevicesTestSuite) TestEmailLinksAreThrottledPerLink() {
	budi := s.User("Budi", "budi@example.com")
	s.login("budi@example.com", uaMacChrome)
	s.login("budi@example.com", uaWinFirefox)
	var row models.UserDevice
	s.Nil(facades.Orm().Query().Where("user_id", budi.ID).Where("os", "Windows").First(&row))
	raw, err := services.NewDeviceService().IssueRevokeToken(&row)
	s.Nil(err)

	for i := 0; i < 12; i++ {
		s.get(nil, uaMacChrome, "/devices/revoke/not-a-real-token-"+strconv.Itoa(i))
	}
	s.post(nil, uaMacChrome, "/devices/revoke/"+raw).AssertFound()
	s.Equal(int64(1), s.activeDevices(budi))

	for i := 0; i < 10; i++ {
		s.get(nil, uaMacChrome, "/devices/revoke/"+raw)
	}
	s.get(nil, uaMacChrome, "/devices/revoke/"+raw).AssertTooManyRequests()
}

// Admins see a user's devices and can sign them out everywhere.
func (s *DevicesTestSuite) TestAdminSignsUserOutEverywhere() {
	budi := s.User("Budi", "budi@example.com")
	phone := s.login("budi@example.com", uaIPhone)
	s.Admin("Root", "admin@saas.test")
	admin := s.adminLogin("admin@saas.test")

	detail := s.Content(s.get(admin, uaMacChrome, fmt.Sprintf("/admin/users/%d", budi.ID)))
	s.Contains(detail, "Safari · iPhone")

	s.post(admin, uaMacChrome, fmt.Sprintf("/admin/users/%d/devices/sign-out", budi.ID)).AssertFound()
	s.Equal(int64(0), s.activeDevices(budi))
	s.get(phone, uaIPhone, "/settings/profile").AssertFound()
}

// Over the admin limit, the least recently used device is signed out.
func (s *DevicesTestSuite) TestDeviceLimit() {
	budi := s.User("Budi", "budi@example.com")
	s.Empty(s.settings.Update(map[string]string{"limits.devices": "2"}))

	first := s.login("budi@example.com", uaMacChrome)
	s.login("budi@example.com", uaIPhone)
	s.login("budi@example.com", uaWinFirefox)

	s.Equal(int64(2), s.activeDevices(budi))
	s.get(first, uaMacChrome, "/settings/profile").AssertFound()
	s.NotEmpty(s.settings.Update(map[string]string{"limits.devices": "101"}))
}

// Switched off: no devices page, no checks, nothing recorded.
func (s *DevicesTestSuite) TestFeatureOff() {
	budi := s.User("Budi", "budi@example.com")
	s.Empty(s.settings.Update(map[string]string{services.FeatureSettingKey(services.FeatureDevices): "false"}))

	cookie := s.login("budi@example.com", uaMacChrome)
	s.get(cookie, uaMacChrome, "/settings/devices").AssertNotFound()
	s.get(cookie, uaMacChrome, "/settings/profile").AssertOk()
	s.Equal(int64(0), s.activeDevices(budi))
}

// Impersonation is the admin's session, not one of the member's devices.
func (s *DevicesTestSuite) TestImpersonationIsNotADevice() {
	budi := s.User("Budi", "budi@example.com")
	s.Admin("Root", "admin@saas.test")
	admin := s.adminLogin("admin@saas.test")

	res := s.post(admin, uaMacChrome, fmt.Sprintf("/admin/users/%d/impersonate", budi.ID))
	res.AssertFound()
	session := s.cookieOr(res, admin)
	s.get(session, uaMacChrome, "/settings/profile").AssertOk()
	s.Equal(int64(0), s.activeDevices(budi))
}

func (s *DevicesTestSuite) fingerprint(ua string) string {
	browser, os := support.ParseUserAgent(ua)
	return browser + "|" + os
}

func (s *DevicesTestSuite) alerts(user *models.User) int64 {
	count, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", user.ID).Where("type", "security.new_device").Count()
	s.Nil(err)

	return count
}

func (s *DevicesTestSuite) activeDevices(user *models.User) int64 {
	count, err := facades.Orm().Query().Model(&models.UserDevice{}).Where("user_id", user.ID).WhereNull("revoked_at").Count()
	s.Nil(err)

	return count
}

func (s *DevicesTestSuite) login(email, ua string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).WithHeader("User-Agent", ua).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()

	return s.cookieOr(res, nil)
}

func (s *DevicesTestSuite) adminLogin(email string) *http.Cookie {
	raw, err := s.adminAuth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
	s.Nil(err)

	return s.cookieOr(res, nil)
}

func (s *DevicesTestSuite) cookieOr(res testinghttp.Response, fallback *http.Cookie) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}
	if fallback == nil {
		s.FailNow("session cookie missing")
	}

	return fallback
}

func (s *DevicesTestSuite) request(cookie *http.Cookie, ua string) testinghttp.Request {
	req := s.Http(s.T()).WithHeader("User-Agent", ua)
	if cookie != nil {
		req = req.WithCookie(cookie)
	}

	return req
}

func (s *DevicesTestSuite) get(cookie *http.Cookie, ua, uri string) testinghttp.Response {
	res, err := s.request(cookie, ua).Get(uri)
	s.Nil(err)

	return res
}

func (s *DevicesTestSuite) post(cookie *http.Cookie, ua, uri string) testinghttp.Response {
	res, err := s.request(cookie, ua).WithHeader("Content-Type", "application/x-www-form-urlencoded").Post(uri, strings.NewReader(""))
	s.Nil(err)

	return res
}

func (s *DevicesTestSuite) del(cookie *http.Cookie, ua, uri string) testinghttp.Response {
	res, err := s.request(cookie, ua).WithHeader("Content-Type", "application/x-www-form-urlencoded").Delete(uri, strings.NewReader(""))
	s.Nil(err)

	return res
}

// A session's first requests may run together: the device is registered
// once and both get its id.
func (s *DevicesTestSuite) TestOverlappingFirstRequestsRegisterOneDevice() {
	session := fmt.Sprintf("session-%d", time.Now().UnixNano())
	var calls atomic.Int64
	register := func() (uint, error) {
		id := calls.Add(1)
		time.Sleep(50 * time.Millisecond)
		return uint(id), nil
	}

	ids := make([]uint, 2)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids[i], _ = services.RegisterDeviceOnce(session, register)
		}()
	}
	wg.Wait()
	s.Equal([]uint{1, 1}, ids)
	s.Equal(int64(1), calls.Load(), "one device for the session")

	other, ok := services.RegisterDeviceOnce(session+"-other", register)
	s.True(ok)
	s.Equal(uint(2), other)
}

// A database that does not answer is no sign-out, and a sign-out it did not
// take is not reported as done.
func (s *DevicesTestSuite) TestDatabaseErrorsNeitherSignOutNorPretendTo() {
	budi := s.User("Budi", "budi@example.com")
	s.Admin("Root", "admin@saas.test")
	member := s.login("budi@example.com", uaMacChrome)
	admin := s.adminLogin("admin@saas.test")

	for _, table := range []string{"user_devices", "users"} {
		s.WithoutTable(table, func() {
			s.get(member, uaMacChrome, "/settings/profile").AssertStatus(http.StatusInternalServerError)
		})
		s.get(member, uaMacChrome, "/settings/profile").AssertOk()
	}
	s.WithoutTable("admins", func() {
		s.get(admin, uaMacChrome, "/admin/dashboard").AssertStatus(http.StatusInternalServerError)
	})
	s.get(admin, uaMacChrome, "/admin/dashboard").AssertOk()

	devices := services.NewDeviceService()
	s.WithoutTable("user_devices", func() {
		_, err := devices.RevokeOthers(budi, 0)
		s.NotNil(err)
		_, err = devices.Revoke(budi, 1)
		s.NotNil(err)
		s.NotErrorIs(err, services.ErrDeviceNotFound)
	})
	s.Equal(int64(1), s.activeDevices(budi))
}
