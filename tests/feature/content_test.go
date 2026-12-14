package feature

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	tests.FeatureSuite
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	banners   *services.BannerService
	news      *services.NewsService
	bannerDir string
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
	s.bannerDir = filepath.Join(s.TempUploadDisk(), services.BannerFolder)

	owner := s.User("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Require().Nil(err)
	s.team = team
	s.member = s.MemberLogin("budi@example.com")

	s.Admin("Root", "admin@saas.test")
	s.admin = s.AdminLogin("admin@saas.test")
}

// The admin adds, edits and deletes banners; images are checked, stored on
// disk, replaced and removed, and every change is logged.
func (s *ContentTestSuite) TestAdminManagesBanners() {
	s.Contains(s.Content(s.Get(s.admin, "/admin/banners")), "No banners yet.")

	missing := s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Promo"}, nil)
	missing.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.Content(missing), "Choose an image.")

	badLink := s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Promo", "link_url": "javascript:alert(1)"}, pngBytes())
	badLink.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.Content(badLink), "Use a full http(s) address")

	notImage := s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Promo"}, []byte("plain text"))
	notImage.AssertStatus(http.StatusUnprocessableEntity)
	s.Contains(s.Content(notImage), "Use a JPG, PNG or WebP image.")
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
	s.FileExists(filepath.Join(s.bannerDir, banner.ImageFile))

	list := s.Content(s.Get(s.admin, "/admin/banners"))
	s.Contains(list, fmt.Sprintf(`data-banner="%d"`, banner.ID))
	s.Contains(list, "https://example.com/promo")
	s.Get(s.admin, fmt.Sprintf("/admin/banners/%d/image", banner.ID)).AssertOk()
	s.Contains(s.Content(s.Get(s.admin, fmt.Sprintf("/admin/banners/%d/edit", banner.ID))), `value="Promo"`)
	res, err := s.Http(s.T()).WithCookie(s.admin).WithHeader("HX-Request", "true").Get(fmt.Sprintf("/admin/banners/%d/edit", banner.ID))
	s.Require().Nil(err)
	fragment := s.Content(res)
	s.Contains(fragment, `id="banner-form"`)
	s.NotContains(fragment, "<html", "the modal gets the form only")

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
	s.NoFileExists(filepath.Join(s.bannerDir, banner.ImageFile))

	s.request(s.admin, "DELETE", fmt.Sprintf("/admin/banners/%d", banner.ID)).AssertFound()
	s.Empty(s.banners.All())
	s.NoFileExists(filepath.Join(s.bannerDir, replaced.ImageFile))

	for _, action := range []string{"admin.banner_created", "admin.banner_updated", "admin.banner_deleted"} {
		count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", action).Count()
		s.Nil(err)
		s.Positive(count, action)
	}

	// Members never reach the panel.
	s.Get(s.member, "/admin/banners").AssertFound()
}

// The admin writes drafts, publishes now or schedules; the status follows.
func (s *ContentTestSuite) TestAdminWritesNews() {
	invalid := s.post(s.admin, "/admin/news", "title=&body=&status=published&published_at=nope")
	invalid.AssertStatus(http.StatusUnprocessableEntity)
	body := s.Content(invalid)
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

	list := s.Content(s.Get(s.admin, "/admin/news?status=scheduled"))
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
	active, err := s.banners.Create(nil, services.BannerInput{Title: "Shown", Active: true, LinkURL: "/news", Image: pngBytes()})
	s.Nil(err)
	hidden, err := s.banners.Create(nil, services.BannerInput{Title: "Hidden", Active: false, Image: pngBytes()})
	s.Nil(err)
	live := s.article("Holiday notice", "Dear partners,\n\nOffices are closed on Friday.", "")
	draft := s.article("Secret draft", "Not yet", "draft")
	later := s.article("Coming soon", "Later", carbon.Now().AddDays(2).StdTime().Format("2006-01-02T15:04"))

	dashboard := s.Content(s.Get(s.member, fmt.Sprintf("/teams/%d/dashboard", s.team.ID)))
	s.Contains(dashboard, `data-banners="1"`)
	s.Contains(dashboard, fmt.Sprintf(`data-banner="%d"`, active.ID))
	s.NotContains(dashboard, fmt.Sprintf(`data-banner="%d"`, hidden.ID))
	s.Contains(dashboard, `id="dashboard-news"`)
	s.Contains(dashboard, fmt.Sprintf(`data-news="%d"`, live.ID))
	s.NotContains(dashboard, "Secret draft")
	s.NotContains(dashboard, "Coming soon")
	s.Contains(dashboard, `href="/news"`)

	s.Get(s.member, fmt.Sprintf("/banners/%d/image", active.ID)).AssertOk()
	s.Get(s.member, fmt.Sprintf("/banners/%d/image", hidden.ID)).AssertNotFound()

	list := s.Content(s.Get(s.member, "/news"))
	s.Contains(list, "Holiday notice")
	s.Contains(list, ">New<")
	s.Get(s.member, fmt.Sprintf("/news/%d", draft.ID)).AssertNotFound()
	s.Get(s.member, fmt.Sprintf("/news/%d", later.ID)).AssertNotFound()

	page := s.Content(s.Get(s.member, fmt.Sprintf("/news/%d", live.ID)))
	s.Contains(page, "Offices are closed on Friday.")
	s.Contains(page, "1 reader")
	s.Get(s.member, fmt.Sprintf("/news/%d", live.ID)).AssertOk()
	s.Equal(uint(1), s.find("Holiday notice").Views, "a reader counts once")
	s.NotContains(s.Content(s.Get(s.member, "/news")), ">New<")

	s.User("Citra", "citra@example.com")
	s.Get(s.MemberLogin("citra@example.com"), fmt.Sprintf("/news/%d", live.ID)).AssertOk()
	s.Equal(uint(2), s.find("Holiday notice").Views)
}

// The article page links to the older and newer article and lists others;
// drafts never show up there.
func (s *ContentTestSuite) TestArticleLinksNeighbours() {
	older := s.article("First notice", "One", carbon.Now().SubDays(3).StdTime().Format("2006-01-02T15:04"))
	middle := s.article("Second notice", "Two", carbon.Now().SubDays(2).StdTime().Format("2006-01-02T15:04"))
	newer := s.article("Third notice", "Three", carbon.Now().SubDays(1).StdTime().Format("2006-01-02T15:04"))
	s.article("Hidden draft", "Draft", "draft")

	page := s.Content(s.Get(s.member, fmt.Sprintf("/news/%d", middle.ID)))
	s.Contains(page, fmt.Sprintf(`href="/news/%d" class="news-pager-link" rel="prev"`, older.ID))
	s.Contains(page, fmt.Sprintf(`href="/news/%d" class="news-pager-link news-pager-next" rel="next"`, newer.ID))
	s.Contains(page, "<title>Second notice · ")
	s.Contains(page, "1 min read")
	s.NotContains(page, "Hidden draft")

	first := s.Content(s.Get(s.member, fmt.Sprintf("/news/%d", older.ID)))
	s.NotContains(first, `rel="prev"`)
	s.Contains(first, `rel="next"`)
}

// Emoji work in titles and bodies end to end; NUL bytes, invalid UTF-8 and
// control characters are refused (400) on every route before any handler.
func (s *ContentTestSuite) TestEmojiPassAndBadBytesAreRefused() {
	title := "🎉 Promo spesial 🇮🇩 👨‍👩‍👧"
	s.post(s.admin, "/admin/news", url.Values{"title": {title}, "body": {"Halo 👋\n\nSampai jumpa ❤️"}, "status": {"published"}}.Encode()).AssertFound()
	row := s.find(title)
	page := s.Content(s.Get(s.member, fmt.Sprintf("/news/%d", row.ID)))
	s.Contains(page, title)
	s.Contains(page, "Sampai jumpa ❤️")

	for _, bad := range []string{"a\x00b", "a\xffb", "a\x1bb"} {
		s.post(s.admin, "/admin/news", url.Values{"title": {bad}, "body": {"x"}, "status": {"draft"}}.Encode()).AssertStatus(http.StatusBadRequest)
		s.patch(s.member, "/settings/profile", url.Values{"name": {bad}, "locale": {"en"}}.Encode()).AssertStatus(http.StatusBadRequest)
		s.Get(s.admin, "/admin/users?q="+url.QueryEscape(bad)).AssertStatus(http.StatusBadRequest)
	}
	_, total := s.news.List(services.NewsFilter{}, 10, 0)
	s.Equal(int64(1), total)

	// Tabs and line breaks stay allowed (multi-line bodies).
	s.post(s.admin, "/admin/news", url.Values{"title": {"Tabs"}, "body": {"a\tb\r\nc"}, "status": {"draft"}}.Encode()).AssertFound()
}

// The dashboard content is cached, yet every admin change shows on the next
// load, and a scheduled article appears once its time has come even though
// the cached entry is still fresh.
func (s *ContentTestSuite) TestDashboardCacheFollowsChanges() {
	dashboard := fmt.Sprintf("/teams/%d/dashboard", s.team.ID)
	first, err := s.banners.Create(nil, services.BannerInput{Title: "First", Active: true, Image: pngBytes()})
	s.Nil(err)
	s.article("Old news", "Body", "")
	page := s.Content(s.Get(s.member, dashboard))
	s.Contains(page, `data-banners="1"`)
	s.Contains(page, "Old news")

	// A change behind the app's back (no admin write) is not seen: cached.
	_, err = facades.Orm().Query().Exec("UPDATE news SET title = 'Sneaky edit' WHERE title = 'Old news'")
	s.Nil(err)
	s.Contains(s.Content(s.Get(s.member, dashboard)), "Old news")

	// Admin writes through the panel: the next load shows them.
	s.multipart(s.admin, "POST", "/admin/banners", map[string]string{"title": "Second", "is_active": "true"}, pngBytes()).AssertFound()
	s.PostForm(s.admin, "/admin/news", "title=Fresh+news&body=Body&status=published").AssertFound()
	page = s.Content(s.Get(s.member, dashboard))
	s.Contains(page, `data-banners="2"`)
	s.Contains(page, "Fresh news")

	s.request(s.admin, "DELETE", fmt.Sprintf("/admin/banners/%d", first.ID)).AssertFound()
	fresh := s.find("Fresh news")
	s.patch(s.admin, fmt.Sprintf("/admin/news/%d", fresh.ID), "title=Renamed+news&body=Body&status=published").AssertFound()
	page = s.Content(s.Get(s.member, dashboard))
	s.Contains(page, `data-banners="1"`)
	s.Contains(page, "Renamed news")
	s.NotContains(page, "Fresh news")

	// A scheduled article: hidden now, shown once the clock passes its time.
	s.article("Scheduled news", "Body", carbon.Now().AddMinutes(10).StdTime().Format("2006-01-02T15:04"))
	s.NotContains(s.Content(s.Get(s.member, dashboard)), "Scheduled news")
	carbon.SetTestNow(carbon.Now().AddMinutes(12))
	defer carbon.ClearTestNow()
	s.Contains(s.Content(s.Get(s.member, dashboard)), "Scheduled news")
}

// Publishing announces the article once to every onboarded, active member,
// in their locale; scheduled articles wait for their time; nothing is
// stored while notifications are off.
func (s *ContentTestSuite) TestPublishingNotifiesMembers() {
	ayu := s.User("Ayu", "ayu@example.com")
	ayu.Locale = "id"
	s.Nil(facades.Orm().Query().Save(ayu))
	suspended := s.User("Gone", "gone@example.com")
	_, err := facades.Orm().Query().Model(suspended).Update("suspended_at", carbon.NewDateTime(carbon.Now()))
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.User{Name: "New", Email: "new@example.com", Locale: "en"})) // not onboarded

	notifications := func(email string) []models.Notification {
		var user models.User
		s.Require().Nil(facades.Orm().Query().Where("email", email).First(&user))
		var rows []models.Notification
		s.Nil(facades.Orm().Query().Where("user_id", user.ID).Where("type", "news.published").Get(&rows))
		return rows
	}

	live := s.article("Holiday notice", "Offices are closed on Friday.", "")
	s.article("Draft only", "x", "draft")
	later := s.article("Coming soon", "x", carbon.Now().AddMinutes(10).StdTime().Format("2006-01-02T15:04"))

	articles, written, err := s.news.NotifyDue()
	s.Nil(err)
	s.Equal(1, articles)
	s.Equal(2, written) // Budi + Ayu
	budi := notifications("budi@example.com")
	s.Require().Len(budi, 1)
	s.Equal("News: Holiday notice", budi[0].Title)
	s.Contains(string(budi[0].Data), fmt.Sprintf("/news/%d", live.ID))
	s.Equal("Berita: Holiday notice", notifications("ayu@example.com")[0].Title)
	s.Empty(notifications("gone@example.com"))
	s.Empty(notifications("new@example.com"))

	// Run again: nothing new. The scheduled one goes out when its time comes.
	articles, _, err = s.news.NotifyDue()
	s.Nil(err)
	s.Zero(articles)
	carbon.SetTestNow(carbon.Now().AddMinutes(12))
	defer carbon.ClearTestNow()
	articles, _, err = s.news.NotifyDue()
	s.Nil(err)
	s.Equal(1, articles)
	s.Len(notifications("budi@example.com"), 2)
	s.Contains(s.Content(s.Get(s.member, "/notifications?type=news")), "News: Coming soon")
	_ = later

	// Notifications off: the article is handled but nothing is stored.
	s.switchFeature(services.FeatureNotifications, false)
	s.article("Quiet one", "x", "")
	articles, written, err = s.news.NotifyDue()
	s.Nil(err)
	s.Equal(1, articles)
	s.Zero(written)
	s.switchFeature(services.FeatureNotifications, true)
	articles, _, err = s.news.NotifyDue()
	s.Nil(err)
	s.Zero(articles, "a handled article is never announced later")
}

// Announcements commit a batch at a time: a run that died partway leaves
// its cursor, and once its lease lapses the next run notifies only the
// members after it. An article another run still holds is left alone.
func (s *ContentTestSuite) TestNotifyResumesAfterACrash() {
	ayu := s.User("Ayu", "ayu@example.com")
	var budi models.User
	s.Require().Nil(facades.Orm().Query().Where("email", "budi@example.com").First(&budi))
	s.Require().Less(budi.ID, ayu.ID)

	crashed := s.article("Crashed run", "x", "")
	held := s.article("Held elsewhere", "x", "")
	// The crashed run had notified Budi (cursor) and its lease lapsed;
	// another run holds the second article right now.
	_, err := facades.Orm().Query().Table("news").Where("id", crashed.ID).Update(map[string]any{
		"notify_cursor": budi.ID, "notify_lease_until": carbon.NewDateTime(carbon.Now().SubMinutes(1)),
	})
	s.Nil(err)
	_, err = facades.Orm().Query().Table("news").Where("id", held.ID).
		Update("notify_lease_until", carbon.NewDateTime(carbon.Now().AddMinutes(3)))
	s.Nil(err)

	articles, written, err := s.news.NotifyDue()
	s.Nil(err)
	s.Equal(1, articles)
	s.Equal(1, written, "only Ayu, after the cursor")
	count := func(userID uint) int64 {
		n, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", userID).Where("type", "news.published").Count()
		s.Nil(err)
		return n
	}
	s.Zero(count(budi.ID))
	s.Equal(int64(1), count(ayu.ID))
	s.NotNil(s.find("Crashed run").NotifiedAt)
	s.Nil(s.find("Held elsewhere").NotifiedAt, "left to the run holding it")

	// The holder dies too: after its lease the article goes out once.
	carbon.SetTestNow(carbon.Now().AddMinutes(6))
	defer carbon.ClearTestNow()
	articles, written, err = s.news.NotifyDue()
	s.Nil(err)
	s.Equal(1, articles)
	s.Equal(2, written)
}

// A save from a form read before the image was replaced changes nothing:
// the row keeps the new image, and a deleted banner stays deleted.
func (s *ContentTestSuite) TestStaleBannerFormSavesNothing() {
	banner, err := s.banners.Create(nil, services.BannerInput{Title: "Spring", Active: true, Image: pngBytes()})
	s.Require().Nil(err)
	stale := *banner

	s.Require().Nil(s.banners.Update(banner, services.BannerInput{Title: "Spring", Active: true, Image: pngBytes()}))
	s.NoFileExists(filepath.Join(s.bannerDir, stale.ImageFile))

	staleCopy := stale
	s.ErrorIs(s.banners.Update(&staleCopy, services.BannerInput{Title: "Summer", Active: true}), services.ErrBannerChanged)
	var kept models.Banner
	s.Require().Nil(facades.Orm().Query().Find(&kept, banner.ID))
	s.Equal("Spring", kept.Title)
	s.Equal(banner.ImageFile, kept.ImageFile)
	s.FileExists(filepath.Join(s.bannerDir, kept.ImageFile))

	s.Nil(s.banners.Delete(&stale))
	s.NoFileExists(filepath.Join(s.bannerDir, banner.ImageFile))
	staleCopy = stale
	s.ErrorIs(s.banners.Update(&staleCopy, services.BannerInput{Title: "Back", Active: true}), services.ErrBannerChanged)
	count, err := facades.Orm().Query().Model(&models.Banner{}).Count()
	s.Nil(err)
	s.Zero(count)
}

// Editor images no article shows are deleted once past their grace; the
// ones an article shows stay.
func (s *ContentTestSuite) TestUnshownNewsImagesArePruned() {
	dir := filepath.Join(filepath.Dir(s.bannerDir), services.NewsImageFolder)
	s.Require().Nil(os.MkdirAll(dir, 0o755))
	shown, dropped := strings.Repeat("a", 32)+".png", strings.Repeat("b", 32)+".jpg"
	for _, name := range []string{shown, dropped} {
		s.Require().Nil(os.WriteFile(filepath.Join(dir, name), []byte("img"), 0o600))
	}
	s.Require().Nil(facades.Orm().Query().Create(&models.News{
		Title: "With a picture", Format: services.NewsFormatHTML,
		Body: `<p><img src="` + services.NewsImagePath + shown + `"></p>`,
	}))

	deleted, err := services.PruneNewsImages(time.Hour)
	s.Nil(err)
	s.Zero(deleted, "within the grace a form may still be saved with it")
	deleted, err = services.PruneNewsImages(0)
	s.Nil(err)
	s.Equal(int64(1), deleted)
	s.FileExists(filepath.Join(dir, shown))
	s.NoFileExists(filepath.Join(dir, dropped))
}

// Editing an article writes the form only: views counted meanwhile and
// the announcement state stay.
func (s *ContentTestSuite) TestEditKeepsViewsAndNotifyState() {
	row := s.article("Original", "x", "")
	_, _, err := s.news.NotifyDue()
	s.Nil(err)
	_, err = facades.Orm().Query().Table("news").Where("id", row.ID).Update("views", 7)
	s.Nil(err)

	s.Nil(s.news.Update(row, services.NewsInput{Title: "Renamed", Body: "y", Publish: true}))
	fresh := s.find("Renamed")
	s.Equal(uint(7), fresh.Views)
	s.NotNil(fresh.NotifiedAt)
}

// The editor's HTML is sanitized against an allowlist: formatting and our
// own uploaded images stay; scripts, handlers, javascript: links, foreign
// images and styles other than text-align go. Lists show text only.
func (s *ContentTestSuite) TestRichTextIsSanitized() {
	upload := func(data []byte) testinghttp.Response {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("image", "photo.png")
		s.Nil(err)
		_, _ = part.Write(data)
		s.Nil(writer.Close())
		res, err := s.Http(s.T()).WithCookie(s.admin).WithHeader("Content-Type", writer.FormDataContentType()).Post("/admin/news/images", &body)
		s.Require().Nil(err)
		return res
	}
	upload([]byte("not an image")).AssertStatus(http.StatusUnprocessableEntity)
	ok := upload(pngBytes())
	ok.AssertOk()
	var answer map[string]string
	s.Nil(json.Unmarshal([]byte(s.Content(ok)), &answer))
	s.Regexp(`^/media/news/[a-f0-9]{32}\.png$`, answer["url"])
	s.Get(s.member, answer["url"]).AssertOk()

	html := `<h3>Libur nasional</h3><p style="text-align: center; color: red" onclick="steal()">Dear <strong>Partner</strong> 💰</p>` +
		`<ul><li>satu</li><li>dua</li></ul><script>alert(1)</script>` +
		`<p><a href="javascript:alert(1)">bad</a> <a href="https://example.com">good</a></p>` +
		`<img src="` + answer["url"] + `" alt="ok"><img src="https://evil.example/x.png">`
	s.PostForm(s.admin, "/admin/news", url.Values{"title": {"Rich"}, "body": {html}, "status": {"published"}}.Encode()).AssertFound()
	row := s.find("Rich")
	s.Equal(services.NewsFormatHTML, row.Format)
	for _, gone := range []string{"<script", "onclick", "javascript:", "evil.example", "color: red"} {
		s.NotContains(row.Body, gone)
	}
	for _, kept := range []string{"<h3>Libur nasional</h3>", "<strong>Partner</strong>", `style="text-align: center"`, "<li>dua</li>", answer["url"], `href="https://example.com"`} {
		s.Contains(row.Body, kept)
	}

	page := s.Content(s.Get(s.member, fmt.Sprintf("/news/%d", row.ID)))
	s.Contains(page, "<strong>Partner</strong>")
	s.NotContains(page, "alert(1)")
	list := s.Content(s.Get(s.member, "/news"))
	s.Contains(list, "Libur nasional Dear Partner 💰")
	s.NotContains(list, "&lt;strong")
}

// The editor's image limit and the banner hint follow their features'
// settings.
func (s *ContentTestSuite) TestImageLimitsFollowTheirSettings() {
	s.Contains(s.Content(s.Get(s.admin, "/admin/banners/create")), "max 2 MB")
	s.Empty(services.NewSettingsService().Update(map[string]string{"news.image_max_mb": "1", "banners.image_max_mb": "3"}))
	s.Contains(s.Content(s.Get(s.admin, "/admin/banners/create")), "max 3 MB")

	big := append(pngBytes(), make([]byte, 1100<<10)...)
	res := s.multipart(s.admin, "POST", "/admin/news/images", nil, big)
	res.AssertStatus(http.StatusUnprocessableEntity)
	var answer map[string]string
	s.Nil(json.Unmarshal([]byte(s.Content(res)), &answer))
	s.Equal("The image must be 1 MB or smaller.", answer["error"])
}

// The dashboard lists the 4 latest articles, no pager; the rest are under
// View all.
func (s *ContentTestSuite) TestDashboardListsTheLatestFourArticles() {
	for i := 1; i <= 6; i++ {
		s.article(fmt.Sprintf("Article %d", i), "Body", carbon.Now().SubMinutes(10-i).StdTime().Format("2006-01-02T15:04"))
	}
	dashboard := s.Content(s.Get(s.member, fmt.Sprintf("/teams/%d/dashboard", s.team.ID)))
	s.Equal(4, strings.Count(dashboard, `class="news-item"`))
	s.NotContains(dashboard, "news-dots")
	s.Contains(dashboard, "Article 6")
	s.NotContains(dashboard, ">Article 2")
	s.Contains(dashboard, `href="/news"`)
}

// Switching a feature off hides its part of the dashboard and its menus.
func (s *ContentTestSuite) TestFeatureSwitchesHideTheDashboardRow() {
	_, err := s.banners.Create(nil, services.BannerInput{Title: "Shown", Active: true, Image: pngBytes()})
	s.Nil(err)
	s.article("Holiday notice", "Body", "")
	dashboard := fmt.Sprintf("/teams/%d/dashboard", s.team.ID)

	s.switchFeature(services.FeatureBanners, false)
	page := s.Content(s.Get(s.member, dashboard))
	s.NotContains(page, "banner-carousel")
	s.Contains(page, `id="dashboard-news"`)
	s.NotContains(s.Content(s.Get(s.admin, "/admin/dashboard")), `href="/admin/banners"`)

	s.switchFeature(services.FeatureNews, false)
	page = s.Content(s.Get(s.member, dashboard))
	s.NotContains(page, `id="dashboard-news"`)
	s.NotContains(page, `href="/news"`)

	s.switchFeature(services.FeatureBanners, true)
	s.switchFeature(services.FeatureNews, true)
	page = s.Content(s.Get(s.member, dashboard))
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

// A double submit of the news or banner form saves one row (and one image).
func (s *ContentTestSuite) TestDoubleSubmitCreatesOneArticleAndBanner() {
	var admin models.Admin
	s.Require().Nil(facades.Orm().Query().Where("email", "admin@saas.test").FirstOrFail(&admin))

	input := services.NewsInput{Title: "Launch", Body: "Hello", Publish: true}
	first, err := s.news.Create(&admin, input)
	s.Require().Nil(err)
	again, err := s.news.Create(&admin, input)
	s.Require().Nil(err)
	s.Equal(first.ID, again.ID)

	banner := services.BannerInput{Title: "Spring", Active: true, Image: pngBytes()}
	one, err := s.banners.Create(&admin, banner)
	s.Require().Nil(err)
	two, err := s.banners.Create(&admin, banner)
	s.Require().Nil(err)
	s.Equal(one.ID, two.ID)

	images, err := os.ReadDir(s.bannerDir)
	s.Nil(err)
	s.Len(images, 1)
	news, err := facades.Orm().Query().Model(&models.News{}).Count()
	s.Nil(err)
	s.Equal(int64(1), news)
}
