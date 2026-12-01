package feature

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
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

// Banners (D22) and news (D23): admin management, the member dashboard row,
// the news pages, reader counting and the feature switches.
type ContentTestSuite struct {
	suite.Suite
	tests.TestCase
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	banners   *services.BannerService
	news      *services.NewsService
	member    *http.Cookie
	admin     *http.Cookie
	team      *models.Team
}

func TestContentTestSuite(t *testing.T) {
	suite.Run(t, new(ContentTestSuite))
}

func (s *ContentTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.adminAuth = services.NewAdminAuthService()
	s.banners = services.NewBannerService()
	s.news = services.NewNewsService()
	services.BannerDir = s.T().TempDir() // never mix test files with storage/app/banners

	owner := s.user("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Require().Nil(err)
	s.team = team
	s.member = s.login("budi@example.com")

	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}))
	s.admin = s.adminLogin("admin@saas.test")
}

// The admin adds, edits and deletes banners; images are checked, stored on
// disk, replaced and removed, and every change is logged.
func (s *ContentTestSuite) TestAdminManagesBanners() {
	s.Contains(s.content(s.get(s.admin, "/admin/banners")), "No banners yet.")

	missing := s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Promo"}, nil)
	missing.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.content(missing), "Choose an image.")

	badLink := s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Promo", "link_url": "javascript:alert(1)"}, pngBytes())
	badLink.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.content(badLink), "Use a full http(s) address")

	notImage := s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Promo"}, []byte("plain text"))
	notImage.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.content(notImage), "Use a JPG, PNG or WebP image.")
	s.Empty(s.banners.All())

	s.multipart(s.admin, "POST", "/admin/banners", map[string]string{
		"title": "Promo", "link_url": "https://example.com/promo", "sort_order": "2", "is_active": "true",
	}, pngBytes()).AssertFound()
	rows := s.banners.All()
	s.Require().Len(rows, 1)
	banner := rows[0]
	s.Equal("Promo", banner.Title)
	s.Equal(2, banner.SortOrder)
	s.True(banner.IsActive)
	s.Equal("image/png", banner.ImageMime)
	s.FileExists(filepath.Join(services.BannerDir, banner.ImageFile))

	list := s.content(s.get(s.admin, "/admin/banners"))
	s.Contains(list, fmt.Sprintf(`data-banner="%d"`, banner.ID))
	s.Contains(list, "https://example.com/promo")
	s.get(s.admin, fmt.Sprintf("/admin/banners/%d/image", banner.ID)).AssertOk()
	s.Contains(s.content(s.get(s.admin, fmt.Sprintf("/admin/banners/%d/edit", banner.ID))), `value="Promo"`)

	// Saving without a new image keeps the file; unchecking hides the banner.
	s.multipart(s.admin, "PATCH", fmt.Sprintf("/admin/banners/%d", banner.ID), map[string]string{"title": "Promo 2", "sort_order": "0"}, nil).AssertFound()
	edited, err := s.banners.Find(banner.ID)
	s.Nil(err)
	s.Equal("Promo 2", edited.Title)
	s.False(edited.IsActive)
	s.Nil(edited.LinkURL)
	s.Equal(banner.ImageFile, edited.ImageFile)

	// A new image replaces the old file.
	s.multipart(s.admin, "PATCH", fmt.Sprintf("/admin/banners/%d", banner.ID), map[string]string{"title": "Promo 2", "is_active": "true"}, pngBytes()).AssertFound()
	replaced, err := s.banners.Find(banner.ID)
	s.Nil(err)
	s.NotEqual(banner.ImageFile, replaced.ImageFile)
	s.NoFileExists(filepath.Join(services.BannerDir, banner.ImageFile))

	s.request(s.admin, "DELETE", fmt.Sprintf("/admin/banners/%d", banner.ID)).AssertFound()
	s.Empty(s.banners.All())
	s.NoFileExists(filepath.Join(services.BannerDir, replaced.ImageFile))

	for _, action := range []string{"admin.banner_created", "admin.banner_updated", "admin.banner_deleted"} {
		count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", action).Count()
		s.Nil(err)
		s.Positive(count, action)
	}

	// Members never reach the panel.
	s.get(s.member, "/admin/banners").AssertFound()
}

// The admin writes drafts, publishes now or schedules; the status follows.
func (s *ContentTestSuite) TestAdminWritesNews() {
	invalid := s.post(s.admin, "/admin/news", "title=&body=&status=published&published_at=nope")
	invalid.AssertStatus(http.StatusUnprocessableEntity)
	body := s.content(invalid)
	s.Contains(body, "Enter a title.")
	s.Contains(body, "Write the article.")
	s.Contains(body, "Enter a valid date and time.")

	s.post(s.admin, "/admin/news", "title=Draft+one&body=Hello&status=draft").AssertFound()
	s.post(s.admin, "/admin/news", "title=Live&body=Hello&status=published").AssertFound()
	future := carbon.Now().AddDays(3).StdTime().Format("2006-01-02T15:04")
	s.post(s.admin, "/admin/news", "title=Later&body=Hello&status=published&published_at="+future).AssertFound()

	statuses := map[string]string{}
	rows, total := s.news.List(services.NewsFilter{}, 10, 0)
	s.Equal(int64(3), total)
	for _, row := range rows {
		statuses[row.Title] = services.NewsStatus(&row)
	}
	s.Equal(map[string]string{"Draft one": "draft", "Live": "published", "Later": "scheduled"}, statuses)

	list := s.content(s.get(s.admin, "/admin/news?status=scheduled"))
	s.Contains(list, "Later")
	s.NotContains(list, "Draft one")

	draft := s.find("Draft one")
	s.patch(s.admin, fmt.Sprintf("/admin/news/%d", draft.ID), "title=Draft+one&body=Now+live&status=published").AssertFound()
	s.Equal(services.NewsPublished, services.NewsStatus(s.find("Draft one")))

	s.request(s.admin, "DELETE", fmt.Sprintf("/admin/news/%d", draft.ID)).AssertFound()
	_, err := s.news.Find(draft.ID)
	s.ErrorIs(err, services.ErrNewsNotFound)
}

// The dashboard shows active banners and published news only; the news
// pages hide drafts and scheduled articles and count each reader once.
func (s *ContentTestSuite) TestMemberSeesPublishedContent() {
	active, err := s.banners.Create(services.BannerInput{Title: "Shown", Active: true, LinkURL: "/news", Image: pngBytes()})
	s.Nil(err)
	hidden, err := s.banners.Create(services.BannerInput{Title: "Hidden", Active: false, Image: pngBytes()})
	s.Nil(err)
	live := s.article("Holiday notice", "Dear partners,\n\nOffices are closed on Friday.", "")
	draft := s.article("Secret draft", "Not yet", "draft")
	later := s.article("Coming soon", "Later", carbon.Now().AddDays(2).StdTime().Format("2006-01-02T15:04"))

	dashboard := s.content(s.get(s.member, fmt.Sprintf("/teams/%d/dashboard", s.team.ID)))
	s.Contains(dashboard, `data-banners="1"`)
	s.Contains(dashboard, fmt.Sprintf(`data-banner="%d"`, active.ID))
	s.NotContains(dashboard, fmt.Sprintf(`data-banner="%d"`, hidden.ID))
	s.Contains(dashboard, `id="dashboard-news"`)
	s.Contains(dashboard, fmt.Sprintf(`data-news="%d"`, live.ID))
	s.NotContains(dashboard, "Secret draft")
	s.NotContains(dashboard, "Coming soon")
	s.Contains(dashboard, `href="/news"`)

	s.get(s.member, fmt.Sprintf("/banners/%d/image", active.ID)).AssertOk()
	s.get(s.member, fmt.Sprintf("/banners/%d/image", hidden.ID)).AssertNotFound()

	list := s.content(s.get(s.member, "/news"))
	s.Contains(list, "Holiday notice")
	s.Contains(list, ">New<")
	s.get(s.member, fmt.Sprintf("/news/%d", draft.ID)).AssertNotFound()
	s.get(s.member, fmt.Sprintf("/news/%d", later.ID)).AssertNotFound()

	page := s.content(s.get(s.member, fmt.Sprintf("/news/%d", live.ID)))
	s.Contains(page, "Offices are closed on Friday.")
	s.Contains(page, "1 reader")
	s.get(s.member, fmt.Sprintf("/news/%d", live.ID)).AssertOk()
	s.Equal(uint(1), s.find("Holiday notice").Views, "a reader counts once")
	s.NotContains(s.content(s.get(s.member, "/news")), ">New<")

	s.user("Citra", "citra@example.com")
	s.get(s.login("citra@example.com"), fmt.Sprintf("/news/%d", live.ID)).AssertOk()
	s.Equal(uint(2), s.find("Holiday notice").Views)
}

// The article page links to the older and newer article and lists others;
// drafts never show up there.
func (s *ContentTestSuite) TestArticleLinksNeighbours() {
	older := s.article("First notice", "One", carbon.Now().SubDays(3).StdTime().Format("2006-01-02T15:04"))
	middle := s.article("Second notice", "Two", carbon.Now().SubDays(2).StdTime().Format("2006-01-02T15:04"))
	newer := s.article("Third notice", "Three", carbon.Now().SubDays(1).StdTime().Format("2006-01-02T15:04"))
	s.article("Hidden draft", "Draft", "draft")

	page := s.content(s.get(s.member, fmt.Sprintf("/news/%d", middle.ID)))
	s.Contains(page, fmt.Sprintf(`href="/news/%d" class="news-pager-link" rel="prev"`, older.ID))
	s.Contains(page, fmt.Sprintf(`href="/news/%d" class="news-pager-link news-pager-next" rel="next"`, newer.ID))
	s.Contains(page, "<title>Second notice · ")
	s.Contains(page, "1 min read")
	s.NotContains(page, "Hidden draft")

	first := s.content(s.get(s.member, fmt.Sprintf("/news/%d", older.ID)))
	s.NotContains(first, `rel="prev"`)
	s.Contains(first, `rel="next"`)
}

// Emoji work in titles and bodies end to end; NUL bytes, invalid UTF-8 and
// control characters are refused (400) on every route before any handler.
func (s *ContentTestSuite) TestEmojiPassAndBadBytesAreRefused() {
	title := "🎉 Promo spesial 🇮🇩 👨‍👩‍👧"
	s.post(s.admin, "/admin/news", url.Values{"title": {title}, "body": {"Halo 👋\n\nSampai jumpa ❤️"}, "status": {"published"}}.Encode()).AssertFound()
	row := s.find(title)
	page := s.content(s.get(s.member, fmt.Sprintf("/news/%d", row.ID)))
	s.Contains(page, title)
	s.Contains(page, "Sampai jumpa ❤️")

	for _, bad := range []string{"a\x00b", "a\xffb", "a\x1bb"} {
		s.post(s.admin, "/admin/news", url.Values{"title": {bad}, "body": {"x"}, "status": {"draft"}}.Encode()).AssertStatus(http.StatusBadRequest)
		s.patch(s.member, "/settings/profile", url.Values{"name": {bad}, "locale": {"en"}}.Encode()).AssertStatus(http.StatusBadRequest)
		s.get(s.admin, "/admin/users?q="+url.QueryEscape(bad)).AssertStatus(http.StatusBadRequest)
	}
	_, total := s.news.List(services.NewsFilter{}, 10, 0)
	s.Equal(int64(1), total)

	// Tabs and line breaks stay allowed (multi-line bodies).
	s.post(s.admin, "/admin/news", url.Values{"title": {"Tabs"}, "body": {"a\tb\r\nc"}, "status": {"draft"}}.Encode()).AssertFound()
}

// Switching a feature off hides its part of the dashboard and its menus.
func (s *ContentTestSuite) TestFeatureSwitchesHideTheDashboardRow() {
	_, err := s.banners.Create(services.BannerInput{Title: "Shown", Active: true, Image: pngBytes()})
	s.Nil(err)
	s.article("Holiday notice", "Body", "")
	dashboard := fmt.Sprintf("/teams/%d/dashboard", s.team.ID)

	s.switchFeature(services.FeatureBanners, false)
	page := s.content(s.get(s.member, dashboard))
	s.NotContains(page, "banner-carousel")
	s.Contains(page, `id="dashboard-news"`)
	s.NotContains(s.content(s.get(s.admin, "/admin/dashboard")), `href="/admin/banners"`)

	s.switchFeature(services.FeatureNews, false)
	page = s.content(s.get(s.member, dashboard))
	s.NotContains(page, `id="dashboard-news"`)
	s.NotContains(page, `href="/news"`)

	s.switchFeature(services.FeatureBanners, true)
	s.switchFeature(services.FeatureNews, true)
	page = s.content(s.get(s.member, dashboard))
	s.Contains(page, "banner-carousel")
	s.Contains(page, `id="dashboard-news"`)
}

func TestBannerLinks(t *testing.T) {
	for link, ok := range map[string]bool{
		"https://example.com/x": true, "http://example.com": true, "/news/1": true,
		"//evil.example": false, "/\\evil": false, "/\t/evil.example": false, "/news 1": false, "https://ok.example/a\\b": false, "javascript:alert(1)": false, "ftp://x": false, "news": false,
	} {
		if services.ValidBannerLink(link) != ok {
			t.Errorf("ValidBannerLink(%q) = %v, want %v", link, !ok, ok)
		}
	}
}

func TestNewsExcerpt(t *testing.T) {
	if got := services.NewsExcerpt("Short\n\ntext", 90); got != "Short text" {
		t.Errorf("short excerpt = %q", got)
	}
	got := services.NewsExcerpt(strings.Repeat("word ", 40), 30)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) > 31 {
		t.Errorf("long excerpt = %q", got)
	}
}

// article publishes one article through the service: at "" = now, "draft",
// or a datetime-local value.
func (s *ContentTestSuite) article(title, body, at string) *models.News {
	input := services.NewsInput{Title: title, Body: body, Publish: at != "draft"}
	if at != "draft" {
		input.PublishedAt = at
	}
	row, err := s.news.Create(nil, input)
	s.Require().Nil(err)

	return row
}

func (s *ContentTestSuite) find(title string) *models.News {
	var row models.News
	s.Require().Nil(facades.Orm().Query().Where("title", title).FirstOrFail(&row))

	return &row
}

func (s *ContentTestSuite) switchFeature(key string, enabled bool) {
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(key): fmt.Sprint(enabled)}))
}

func (s *ContentTestSuite) multipart(cookie *http.Cookie, method, uri string, fields map[string]string, image []byte) testinghttp.Response {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range fields {
		s.Nil(writer.WriteField(name, value))
	}
	if image != nil {
		part, err := writer.CreateFormFile("image", "banner.png")
		s.Nil(err)
		_, err = part.Write(image)
		s.Nil(err)
	}
	s.Nil(writer.Close())

	return s.send(cookie, method, uri, writer.FormDataContentType(), &body)
}

func (s *ContentTestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	return s.send(cookie, "POST", uri, "application/x-www-form-urlencoded", strings.NewReader(form))
}

func (s *ContentTestSuite) patch(cookie *http.Cookie, uri, form string) testinghttp.Response {
	return s.send(cookie, "PATCH", uri, "application/x-www-form-urlencoded", strings.NewReader(form))
}

func (s *ContentTestSuite) request(cookie *http.Cookie, method, uri string) testinghttp.Response {
	return s.send(cookie, method, uri, "application/x-www-form-urlencoded", strings.NewReader(""))
}

func (s *ContentTestSuite) send(cookie *http.Cookie, method, uri, contentType string, body io.Reader) testinghttp.Response {
	req := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", contentType)
	var res testinghttp.Response
	var err error
	switch method {
	case "POST":
		res, err = req.Post(uri, body)
	case "PATCH":
		res, err = req.Patch(uri, body)
	case "DELETE":
		res, err = req.Delete(uri, body)
	}
	s.Require().Nil(err)

	return res
}

func (s *ContentTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Require().Nil(err)

	return res
}

func (s *ContentTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return body
}

func (s *ContentTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ContentTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.sessionCookie(res)
}

func (s *ContentTestSuite) adminLogin(email string) *http.Cookie {
	raw, err := s.adminAuth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.sessionCookie(res)
}

func (s *ContentTestSuite) sessionCookie(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}
	s.FailNow("session cookie missing")

	return nil
}

