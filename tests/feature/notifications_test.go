package feature

import (
	"net/http"
	"strconv"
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

type NotificationsTestSuite struct {
	suite.Suite
	tests.TestCase
	auth          *services.AuthService
	notifications *services.NotificationService
}

func TestNotificationsTestSuite(t *testing.T) {
	suite.Run(t, new(NotificationsTestSuite))
}

func (s *NotificationsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.notifications = services.NewNotificationService()
}

// Acceptance: receiving an invite shows the bell badge (shared unread + preview).
func (s *NotificationsTestSuite) TestInviteShowsBellBadge() {
	budi := s.user("Budi", "budi@example.com")

	ayu := s.user("Ayu", "ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(ayu, "Acme")
	s.Nil(err)
	_, err = services.NewInvitationService().Invite(ayu, team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	cookie := s.login(budi.Email)

	// The badge reads the shared prop; any member page carries it (Budi has no
	// team yet, so /dashboard lands on /teams/create).
	body := s.content(s.get(cookie, "/teams/create"))
	s.Contains(body, `data-unread="1"`)
	s.Contains(body, "Team invitation")
	s.Contains(body, "invited you to join")
	// The bell preview deep-links to the invitation landing page (M11-2).
	s.Contains(body, "/invitations/")
}

// Acceptance: clicking through marks read and follows the deep link.
func (s *NotificationsTestSuite) TestClickThroughMarksReadAndDeepLinks() {
	budi := s.user("Budi", "budi@example.com")
	s.Nil(s.notifications.Notify(budi, "member.joined", "Joined", "Body", map[string]any{"url": "/settings/profile"}))

	cookie := s.login("budi@example.com")
	rows := s.rowsFor(budi)

	res := s.post(cookie, "/notifications/"+nid(rows[0].ID)+"/read")
	res.AssertFound()
	s.Equal("/settings/profile", res.Headers().Get("Location"))

	s.Nil(facades.Orm().Query().Where("id", rows[0].ID).FirstOrFail(&rows[0]))
	s.NotNil(rows[0].ReadAt)

	body := s.content(s.get(cookie, "/notifications"))
	s.Contains(body, `data-unread="0"`)

	// Without data.url the click lands back on the inbox.
	s.Nil(s.notifications.Notify(budi, "team.deleted", "Deleted", "Body", nil))
	rows = s.rowsFor(budi)
	res = s.post(cookie, "/notifications/"+nid(rows[len(rows)-1].ID)+"/read")
	res.AssertFound()
	s.Equal("/notifications", res.Headers().Get("Location"))
}

// Acceptance: notifications of other users are never visible.
func (s *NotificationsTestSuite) TestOtherUsersNeverVisible() {
	budi := s.user("Budi", "budi@example.com")
	citra := s.user("Citra", "citra@example.com")

	s.Nil(s.notifications.Notify(budi, "member.joined", "For Budi", "Budi body", nil))
	s.Nil(s.notifications.Notify(citra, "member.joined", "For Citra", "Citra body", nil))

	cookie := s.login("budi@example.com")

	body := s.content(s.get(cookie, "/notifications"))
	s.Contains(body, "For Budi")
	s.NotContains(body, "For Citra")
	s.NotContains(body, "Citra body")

	// Foreign rows reject the read action with 404 (I14).
	foreign := s.rowsFor(citra)
	s.post(cookie, "/notifications/"+nid(foreign[0].ID)+"/read").AssertStatus(http.StatusNotFound)

	s.Nil(facades.Orm().Query().Where("id", foreign[0].ID).FirstOrFail(&foreign[0]))
	s.Nil(foreign[0].ReadAt)
}

func (s *NotificationsTestSuite) TestMarkAllRead() {
	budi := s.user("Budi", "budi@example.com")
	for i := 0; i < 2; i++ {
		s.Nil(s.notifications.Notify(budi, "member.joined", "T", "B", nil))
	}

	cookie := s.login("budi@example.com")
	res := s.post(cookie, "/notifications/read-all")
	res.AssertFound()
	s.Equal("/notifications", res.Headers().Get("Location"))

	s.Equal(int64(0), services.NewNotificationService().UnreadCount(budi))
}

func (s *NotificationsTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *NotificationsTestSuite) rowsFor(user *models.User) []models.Notification {
	var rows []models.Notification
	s.Nil(facades.Orm().Query().Where("user_id", user.ID).OrderBy("id").Get(&rows))

	return rows
}

func nid(value uint) string {
	return strconv.FormatUint(uint64(value), 10)
}

func (s *NotificationsTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *NotificationsTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *NotificationsTestSuite) post(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(""))
	s.Nil(err)

	return res
}

func (s *NotificationsTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}

// The inbox filters on the notification's date and keeps the range when paging.
func (s *NotificationsTestSuite) TestInboxFiltersByDateRange() {
	budi := s.user("Budi", "budi@example.com")
	s.Nil(s.notifications.Notify(budi, "member.joined", "Old one", "B", nil))
	s.Nil(s.notifications.Notify(budi, "member.joined", "New one", "B", nil))
	rows := s.rowsFor(budi)
	_, err := facades.Orm().Query().Model(&models.Notification{}).Where("id", rows[0].ID).
		Update("created_at", carbon.NewDateTime(carbon.Parse("2020-05-10 12:00:00")))
	s.Nil(err)

	cookie := s.login("budi@example.com")
	all := s.content(s.get(cookie, "/notifications"))
	s.Contains(all, `data-total="2"`)

	filtered := s.content(s.get(cookie, "/notifications?from=2020-05-01&to=2020-05-31"))
	s.Contains(filtered, `data-total="1"`)
	// (The header bell lists the latest notifications whatever the filter.)
	s.Contains(filtered, `data-notification="`+nid(rows[0].ID)+`"`)
	s.NotContains(filtered, `data-notification="`+nid(rows[1].ID)+`"`)
	s.Contains(filtered, `name="from" value="2020-05-01"`)
}

// The inbox filters on read state and on the notification's type.
func (s *NotificationsTestSuite) TestInboxFiltersByStateAndType() {
	budi := s.user("Budi", "budi@example.com")
	s.Nil(s.notifications.Notify(budi, "member.joined", "Joined", "B", nil))
	s.Nil(s.notifications.Notify(budi, "security.email_changed", "Email", "B", nil))
	rows := s.rowsFor(budi)
	_, err := s.notifications.MarkRead(budi, rows[0].ID)
	s.Nil(err)

	cookie := s.login("budi@example.com")
	unread := s.content(s.get(cookie, "/notifications?state=unread"))
	s.Contains(unread, `data-total="1"`)
	s.Contains(unread, `data-notification="`+nid(rows[1].ID)+`"`)

	read := s.content(s.get(cookie, "/notifications?state=read"))
	s.Contains(read, `data-notification="`+nid(rows[0].ID)+`"`)

	security := s.content(s.get(cookie, "/notifications?type=security"))
	s.Contains(security, `data-total="1"`)
	s.Contains(security, `data-category="security"`)

	// Unknown types are ignored.
	s.Contains(s.content(s.get(cookie, "/notifications?type=x%25")), `data-total="2"`)
}
