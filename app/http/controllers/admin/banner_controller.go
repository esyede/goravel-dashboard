package admin

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// BannerController manages the member dashboard carousel (D22, feature
// "banners").
type BannerController struct {
	banners *services.BannerService
}

func NewBannerController() *BannerController {
	return &BannerController{banners: services.NewBannerService()}
}

// Index lists every banner in display order.
func (r *BannerController) Index(ctx http.Context) http.Response {
	filter := services.BannerFilter{Status: ctx.Request().Query("status"), Query: strings.TrimSpace(ctx.Request().Query("q"))}
	if filter.Status != "active" && filter.Status != "hidden" {
		filter.Status = ""
	}
	_, total := r.banners.List(filter, 1, 0)
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	found, _ := r.banners.List(filter, perPage, offset)
	data := views.BannersData{Status: filter.Status, Query: filter.Query,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/banners", Query: url.Values{"status": {filter.Status}, "q": {filter.Query}}, PerPage: perPage}}
	for _, banner := range found {
		row := views.BannerRow{
			ID: banner.ID, Title: banner.Title, SortOrder: banner.SortOrder, Active: banner.IsActive,
			Image: AdminBannerImageURL(&banner),
		}
		if banner.LinkURL != nil {
			row.Link = *banner.LinkURL
		}
		data.Rows = append(data.Rows, row)
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("banners.admin.title")
	p.Subtitle = p.T("banners.admin.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminBannersIndex(p, data))
}

// Create shows an empty form.
func (r *BannerController) Create(ctx http.Context) http.Response {
	return r.render(ctx, http.StatusOK, r.formPage(ctx, nil), views.BannerForm{SortOrder: "0", Active: true, MaxMB: services.BannerImageMaxMB()})
}

// Store saves a new banner (multipart: title, image, link_url, sort_order, is_active).
func (r *BannerController) Store(ctx http.Context) http.Response {
	input, errs := r.input(ctx)
	if len(errs) == 0 {
		errs = r.banners.Validate(input, true)
	}
	if len(errs) > 0 {
		return r.invalid(ctx, nil, errs)
	}

	row, err := r.banners.Create(support.Admin(ctx), input)
	if err != nil {
		facades.Log().Error("banner create: " + err.Error())
		return r.invalid(ctx, nil, map[string]string{"image": "app.errors.server"})
	}

	r.log(ctx, "admin.banner_created", row)
	support.FlashSuccess(ctx, "banners.admin.created")

	return ctx.Response().Redirect(http.StatusFound, "/admin/banners")
}

// Edit shows the form of one banner.
func (r *BannerController) Edit(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.render(ctx, http.StatusOK, r.formPage(ctx, row), r.form(row))
}

// Update saves the form; an empty image field keeps the current image.
func (r *BannerController) Update(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	input, errs := r.input(ctx)
	if len(errs) == 0 {
		errs = r.banners.Validate(input, false)
	}
	if len(errs) > 0 {
		return r.invalid(ctx, row, errs)
	}

	if err := r.banners.Update(row, input); errors.Is(err, services.ErrBannerChanged) {
		support.FlashError(ctx, err.Error())
		return ctx.Response().Redirect(http.StatusFound, "/admin/banners")
	} else if err != nil {
		facades.Log().Error("banner update: " + err.Error())
		return r.invalid(ctx, row, map[string]string{"image": "app.errors.server"})
	}

	r.log(ctx, "admin.banner_updated", row)
	support.FlashSuccess(ctx, "banners.admin.updated")

	return ctx.Response().Redirect(http.StatusFound, "/admin/banners")
}

// Destroy deletes a banner and its image.
func (r *BannerController) Destroy(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	if err := r.banners.Delete(row); err != nil {
		facades.Log().Error("banner delete: " + err.Error())
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/banners")
	}

	r.log(ctx, "admin.banner_deleted", row)
	support.FlashSuccess(ctx, "banners.admin.deleted")

	return ctx.Response().Redirect(http.StatusFound, "/admin/banners")
}

// Image serves a banner image to the panel (inactive ones too).
func (r *BannerController) Image(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	data, mime, err := r.banners.Image(row)
	if err != nil {
		facades.Log().Error("banner image: " + err.Error())
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return views.ImmutableImage(ctx, data, mime)
}

// AdminBannerImageURL is the panel URL of a banner's current image.
func AdminBannerImageURL(row *models.Banner) string {
	return fmt.Sprintf("/admin/banners/%d/image?v=%s", row.ID, strings.TrimSuffix(row.ImageFile, ".img"))
}

// input reads the multipart form. A malformed sort order is reported here;
// the rest is checked by BannerService.Validate.
func (r *BannerController) input(ctx http.Context) (services.BannerInput, map[string]string) {
	errs := map[string]string{}
	input := services.BannerInput{
		Title:   ctx.Request().Input("title"),
		LinkURL: ctx.Request().Input("link_url"),
		Active:  ctx.Request().Input("is_active") == "true",
	}
	if raw := strings.TrimSpace(ctx.Request().Input("sort_order")); raw != "" {
		order, err := strconv.Atoi(raw)
		if err != nil {
			errs["sort_order"] = "banners.errors.sort_order"
		}
		input.SortOrder = order
	}
	if file, err := ctx.Request().File("image"); err == nil && file != nil {
		data, err := os.ReadFile(file.File())
		if err != nil || len(data) == 0 {
			errs["image"] = "banners.errors.image_required"
		} else {
			input.Image = data
		}
	}

	return input, errs
}

// invalid answers 422 with the form and its errors (htmx swaps the form).
func (r *BannerController) invalid(ctx http.Context, row *models.Banner, errs map[string]string) http.Response {
	p := r.formPage(ctx, row)
	form := views.BannerForm{
		Title: ctx.Request().Input("title"), LinkURL: ctx.Request().Input("link_url"),
		SortOrder: ctx.Request().Input("sort_order"), Active: ctx.Request().Input("is_active") == "true",
		Errors: map[string]string{}, MaxMB: services.BannerImageMaxMB(),
	}
	if row != nil {
		form.ID, form.Image = row.ID, AdminBannerImageURL(row)
	}
	for field, key := range errs {
		form.Errors[field] = p.Tf(key, map[string]string{"mb": strconv.Itoa(form.MaxMB)})
	}
	return r.render(ctx, http.StatusUnprocessableEntity, p, form)
}

// render sends the form alone for the modal (htmx), or on its own page.
func (r *BannerController) render(ctx http.Context, status int, p *views.Page, form views.BannerForm) http.Response {
	if views.IsHtmx(ctx) {
		return views.Render(ctx, status, views.AdminBannerForm(p, form))
	}

	return views.Render(ctx, status, views.AdminBannerPage(p, form))
}

func (r *BannerController) form(row *models.Banner) views.BannerForm {
	form := views.BannerForm{
		ID: row.ID, Title: row.Title, SortOrder: strconv.Itoa(row.SortOrder), Active: row.IsActive,
		Image: AdminBannerImageURL(row), Errors: map[string]string{}, MaxMB: services.BannerImageMaxMB(),
	}
	if row.LinkURL != nil {
		form.LinkURL = *row.LinkURL
	}

	return form
}

func (r *BannerController) formPage(ctx http.Context, row *models.Banner) *views.Page {
	p := views.NewAdminPage(ctx)
	if row == nil {
		p.Title = p.T("banners.admin.create")
	} else {
		p.Title = p.T("banners.admin.edit_title")
	}
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("banners.admin.title"), Href: "/admin/banners"},
		{Label: p.Title},
	}

	return p
}

func (r *BannerController) log(ctx http.Context, action string, row *models.Banner) {
	if err := services.Log(ctx, action, "banner", &row.ID, nil, map[string]any{"title": row.Title}); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
}

func (r *BannerController) find(ctx http.Context) (*models.Banner, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("banner"), 10, 64)
	if err != nil {
		return nil, false
	}
	row, err := r.banners.Find(uint(id))

	return row, err == nil
}
