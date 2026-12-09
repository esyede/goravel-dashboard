package admin

import (
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// NewsController writes the announcements members read (D23, feature "news").
type NewsController struct {
	news *services.NewsService
}

func NewNewsController() *NewsController {
	return &NewsController{news: services.NewNewsService()}
}

// Index lists articles, newest first, with a status filter and title search.
func (r *NewsController) Index(ctx http.Context) http.Response {
	filter := services.NewsFilter{Status: ctx.Request().Query("status"), Query: strings.TrimSpace(ctx.Request().Query("q"))}
	switch filter.Status {
	case services.NewsDraft, services.NewsScheduled, services.NewsPublished:
	default:
		filter.Status = ""
	}

	perPage := support.PerPage(ctx)
	page, _ := strconv.Atoi(ctx.Request().Query("page"))
	page = max(page, 1)
	rows, total := r.news.List(filter, perPage, (page-1)*perPage)
	lastPage := max(1, int((total+int64(perPage)-1)/int64(perPage)))
	if page > lastPage {
		page = lastPage
		rows, _ = r.news.List(filter, perPage, (page-1)*perPage)
	}

	data := views.NewsAdminData{
		Status: filter.Status, Query: filter.Query,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/news", Query: url.Values{
			"status": {filter.Status}, "q": {filter.Query},
		}, PerPage: perPage},
	}
	for _, row := range rows {
		data.Rows = append(data.Rows, views.NewsRow{
			ID: row.ID, Title: row.Title, Status: services.NewsStatus(&row), Views: row.Views,
			PublishedAt: support.AdminStamp(row.PublishedAt, "Y-m-d H:i"),
		})
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("news.admin.title")
	p.Subtitle = p.T("news.admin.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminNewsIndex(p, data))
}

// Create shows an empty form (published now by default).
func (r *NewsController) Create(ctx http.Context) http.Response {
	form := views.NewsForm{Publish: true, Timezone: timezone(), Errors: map[string]string{}}

	return views.Render(ctx, http.StatusOK, views.AdminNewsPage(r.formPage(ctx, nil), form))
}

// Store saves a new article (title, body, status, published_at).
func (r *NewsController) Store(ctx http.Context) http.Response {
	input := r.input(ctx)
	if errs := r.news.Validate(input); len(errs) > 0 {
		return r.invalid(ctx, nil, errs)
	}

	row, err := r.news.Create(support.Admin(ctx), input)
	if err != nil {
		facades.Log().Error("news create: " + err.Error())
		return r.invalid(ctx, nil, map[string]string{"title": "app.errors.server"})
	}

	r.log(ctx, "admin.news_created", row)
	support.FlashSuccess(ctx, "news.admin.created")

	return ctx.Response().Redirect(http.StatusFound, "/admin/news")
}

// Edit shows the form of one article.
func (r *NewsController) Edit(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	form := views.NewsForm{
		ID: row.ID, Title: row.Title, Body: services.NewsRowHTML(row), Publish: row.PublishedAt != nil,
		PublishedAt: services.FormatNewsTime(row.PublishedAt), Timezone: timezone(), Errors: map[string]string{},
	}

	return views.Render(ctx, http.StatusOK, views.AdminNewsPage(r.formPage(ctx, row), form))
}

// Update saves the form.
func (r *NewsController) Update(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	input := r.input(ctx)
	if errs := r.news.Validate(input); len(errs) > 0 {
		return r.invalid(ctx, row, errs)
	}
	if err := r.news.Update(row, input); err != nil {
		facades.Log().Error("news update: " + err.Error())
		return r.invalid(ctx, row, map[string]string{"title": "app.errors.server"})
	}

	r.log(ctx, "admin.news_updated", row)
	support.FlashSuccess(ctx, "news.admin.updated")

	return ctx.Response().Redirect(http.StatusFound, "/admin/news")
}

// Destroy deletes an article and its read marks.
func (r *NewsController) Destroy(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	if err := r.news.Delete(row); err != nil {
		facades.Log().Error("news delete: " + err.Error())
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/news")
	}

	r.log(ctx, "admin.news_deleted", row)
	support.FlashSuccess(ctx, "news.admin.deleted")

	return ctx.Response().Redirect(http.StatusFound, "/admin/news")
}

func (r *NewsController) input(ctx http.Context) services.NewsInput {
	return services.NewsInput{
		Title:       ctx.Request().Input("title"),
		Body:        ctx.Request().Input("body"),
		Format:      services.NewsFormatHTML, // the form's editor always posts HTML
		Publish:     ctx.Request().Input("status") == services.NewsPublished,
		PublishedAt: ctx.Request().Input("published_at"),
	}
}

// invalid answers 422 with the form and its errors (htmx swaps the form).
func (r *NewsController) invalid(ctx http.Context, row *models.News, errs map[string]string) http.Response {
	p := r.formPage(ctx, row)
	input := r.input(ctx)
	form := views.NewsForm{
		Title: input.Title, Body: services.SanitizeNewsHTML(input.Body), Publish: input.Publish, PublishedAt: input.PublishedAt,
		Timezone: timezone(), Errors: map[string]string{},
	}
	if row != nil {
		form.ID = row.ID
	}
	for field, key := range errs {
		form.Errors[field] = p.T(key)
	}
	if views.IsHtmx(ctx) {
		return views.Render(ctx, http.StatusUnprocessableEntity, views.AdminNewsForm(p, form))
	}

	return views.Render(ctx, http.StatusUnprocessableEntity, views.AdminNewsPage(p, form))
}

func (r *NewsController) formPage(ctx http.Context, row *models.News) *views.Page {
	p := views.NewAdminPage(ctx)
	if row == nil {
		p.Title = p.T("news.admin.create")
	} else {
		p.Title = p.T("news.admin.edit_title")
	}
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("news.admin.title"), Href: "/admin/news"},
		{Label: p.Title},
	}

	return p
}

func (r *NewsController) log(ctx http.Context, action string, row *models.News) {
	if err := services.Log(ctx, action, "news", &row.ID, nil, map[string]any{"title": row.Title}); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
}

func (r *NewsController) find(ctx http.Context) (*models.News, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("news"), 10, 64)
	if err != nil {
		return nil, false
	}
	row, err := r.news.Find(uint(id))

	return row, err == nil
}

// UploadImage stores an image dropped into the editor and answers its URL
// (JSON {"url": …}; 422 {"error": …} for a bad file).
func (r *NewsController) UploadImage(ctx http.Context) http.Response {
	file, err := ctx.Request().File("image")
	if err != nil || file == nil {
		return ctx.Response().Json(http.StatusUnprocessableEntity, map[string]any{"error": facades.Lang(ctx).Get("news.errors.image_missing")})
	}
	data, err := os.ReadFile(file.File())
	if err != nil {
		return ctx.Response().Json(http.StatusUnprocessableEntity, map[string]any{"error": facades.Lang(ctx).Get("news.errors.image_missing")})
	}
	url, err := services.StoreNewsImage(data)
	if err != nil {
		message := facades.Lang(ctx).Get(err.Error(), translation.Option{Replace: map[string]string{"mb": strconv.Itoa(services.NewsImageMaxMB())}})
		return ctx.Response().Json(http.StatusUnprocessableEntity, map[string]any{"error": message})
	}

	return ctx.Response().Json(http.StatusOK, map[string]any{"url": url})
}

// timezone is the zone the publish time is typed in (the display timezone).
func timezone() string {
	zone := support.AppZone()

	return zone.String() + " (" + support.ZoneOffset(zone) + ")"
}
