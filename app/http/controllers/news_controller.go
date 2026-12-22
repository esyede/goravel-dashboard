package controllers

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

const (
	newsPerPage    = 10
	newsDateLayout = "d-m-Y H:i"
	// newsOthers is how many other articles the article page lists.
	newsOthers = 5
)

// NewsController is the member side of news (feature "news"): the list,
// one article, and the banner images of the dashboard carousel (feature
// "banners").
type NewsController struct {
	news    *services.NewsService
	banners *services.BannerService
}

func NewNewsController() *NewsController {
	return &NewsController{news: services.NewNewsService(), banners: services.NewBannerService()}
}

// Index lists published articles, newest first.
func (r *NewsController) Index(ctx http.Context) http.Response {
	total := r.news.PublishedCount()
	lastPage := max(1, int((total+newsPerPage-1)/newsPerPage))
	page, _ := strconv.Atoi(ctx.Request().Query("page"))
	page = min(max(page, 1), lastPage)

	rows, err := r.news.Published(newsPerPage, (page-1)*newsPerPage)
	if err != nil {
		return views.RenderFailure(ctx, "list news", err)
	}

	p := views.NewPage(ctx)
	p.Title = p.T("news.title")
	p.Subtitle = p.Tf("news.subtitle", map[string]string{"app": p.AppName})
	p.Crumbs = []views.Crumb{{Label: p.Title}}

	data := views.NewsIndexData{
		Items: NewsCards(support.User(ctx), rows, 220),
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/news", Query: url.Values{}, PerPage: newsPerPage},
	}

	return views.Render(ctx, http.StatusOK, views.NewsIndex(p, data))
}

// Show is one published article; opening it counts the member as a reader.
func (r *NewsController) Show(ctx http.Context) http.Response {
	id, err := strconv.ParseUint(ctx.Request().Route("news"), 10, 64)
	if err != nil {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	row, err := r.news.FindPublished(uint(id))
	if err != nil {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	r.news.RecordRead(row, support.User(ctx))

	user := support.User(ctx)
	article := views.NewsArticle{
		ID: row.ID, Title: row.Title, Body: services.NewsRowHTML(row), Views: row.Views,
		Date: support.StampTime(support.Zone(ctx), row.PublishedAt, newsDateLayout), Minutes: services.NewsReadingMinutes(services.NewsRowPlain(row)),
	}
	older, newer := r.news.Neighbors(row)
	for _, card := range NewsCards(user, neighbors(older, newer), 0) {
		if older != nil && card.ID == older.ID {
			article.Older = &card
		} else {
			article.Newer = &card
		}
	}
	others, err := r.news.Published(newsOthers+1, 0)
	if err != nil {
		return views.RenderFailure(ctx, "list news", err)
	}
	for _, card := range NewsCards(user, others, 0) {
		if card.ID != row.ID && len(article.Others) < newsOthers {
			article.Others = append(article.Others, card)
		}
	}

	p := views.NewPage(ctx)
	p.Title = p.T("news.title")
	p.DocTitle = row.Title
	p.Crumbs = []views.Crumb{{Label: p.T("news.title"), Href: "/news"}, {Label: row.Title}}

	return views.Render(ctx, http.StatusOK, views.NewsShow(p, article))
}

func neighbors(rows ...*models.News) []models.News {
	var out []models.News
	for _, row := range rows {
		if row != nil {
			out = append(out, *row)
		}
	}

	return out
}

// NewsImage serves an image uploaded from the news editor (random names;
// served to anyone who has the link, like any article image).
func (r *NewsController) NewsImage(ctx http.Context) http.Response {
	data, mime, err := services.NewsImage(ctx.Request().Route("file"))
	if err != nil {
		return imageNotFound(ctx)
	}

	return views.ImmutableImage(ctx, data, mime)
}

// BannerImage serves an active banner's image to members.
func (r *NewsController) BannerImage(ctx http.Context) http.Response {
	id, err := strconv.ParseUint(ctx.Request().Route("banner"), 10, 64)
	if err != nil {
		return imageNotFound(ctx)
	}
	row, err := r.banners.Find(uint(id))
	if err != nil || !row.IsActive {
		return imageNotFound(ctx)
	}
	data, mime, err := r.banners.Image(row)
	if err != nil {
		facades.Log().Error("banner image: " + err.Error())
		return imageNotFound(ctx)
	}

	return views.ImmutableImage(ctx, data, mime)
}

// imageNotFound answers an <img>: nobody sees a page there, so none of the
// shell's queries run.
func imageNotFound(ctx http.Context) http.Response {
	return ctx.Response().String(http.StatusNotFound, "Not Found")
}

// NewsCards turns articles into list items with excerpts of excerpt runes,
// marking the ones user has not opened yet.
func NewsCards(user *models.User, rows []models.News, excerpt int) []views.NewsCard {
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	read := services.NewNewsService().ReadIDs(user, ids)

	cards := make([]views.NewsCard, 0, len(rows))
	zone := support.UserZone(user)
	for _, row := range rows {
		card := views.NewsCard{
			ID: row.ID, Title: row.Title, Excerpt: services.NewsExcerpt(services.NewsRowPlain(&row), excerpt),
			Date: support.StampTime(zone, row.PublishedAt, newsDateLayout), Views: row.Views, Read: read[row.ID],
		}
		if row.PublishedAt != nil {
			at := row.PublishedAt.StdTime().In(zone)
			card.Day, card.Month = at.Day(), int(at.Month())
		}
		cards = append(cards, card)
	}

	return cards
}

// BannerSlides are the active banners as carousel slides.
func BannerSlides() []views.BannerSlide {
	var slides []views.BannerSlide
	rows := services.NewBannerService().Active()
	// Settings › Features › Banners caps the slides (in sort order).
	if limit := services.NewSettingsService().Int(nil, "banners.dashboard_count"); len(rows) > limit {
		rows = rows[:limit]
	}
	for _, row := range rows {
		slide := views.BannerSlide{
			ID: row.ID, Title: row.Title,
			Image: fmt.Sprintf("/banners/%d/image?v=%s", row.ID, strings.TrimSuffix(row.ImageFile, ".img")),
		}
		if row.LinkURL != nil {
			slide.Link = *row.LinkURL
		}
		slides = append(slides, slide)
	}

	return slides
}
