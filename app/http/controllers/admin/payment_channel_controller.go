package admin

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	appsupport "goravel/app/support"
	"goravel/app/views"
)

// PaymentChannelController manages the payment channels (D25, feature
// "billing"): which gateway processes each channel, its fee, limits, order
// and an on/off switch for maintenance.
type PaymentChannelController struct {
	channels *services.ChannelService
}

func NewPaymentChannelController() *PaymentChannelController {
	return &PaymentChannelController{channels: services.NewChannelService()}
}

// Index lists the channels with provider / status / group / code / name
// filters.
func (r *PaymentChannelController) Index(ctx http.Context) http.Response {
	filter := services.ChannelFilter{
		Gateway: ctx.Request().Query("provider"), Status: ctx.Request().Query("status"), Group: ctx.Request().Query("group"),
		Code: ctx.Request().Query("code"), Name: ctx.Request().Query("name"),
	}
	if filter.Status != "active" && filter.Status != "inactive" {
		filter.Status = ""
	}
	if !services.IsChannelGroup(filter.Group) {
		filter.Group = ""
	}
	_, total := r.channels.List(filter, 1, 0)
	page, lastPage, offset, perPage := appsupport.Paginate(ctx, total)
	rows, _ := r.channels.List(filter, perPage, offset)
	data := views.ChannelsData{Filter: views.ChannelFilterView{
		Provider: filter.Gateway, Status: filter.Status, Group: filter.Group, Code: filter.Code, Name: filter.Name,
	}, Groups: services.ChannelGroups(), Providers: providerOptions(),
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/billing/channels", Query: url.Values{
			"provider": {filter.Gateway}, "status": {filter.Status}, "group": {filter.Group}, "code": {filter.Code}, "name": {filter.Name},
		}, PerPage: perPage}}
	for _, row := range rows {
		data.Rows = append(data.Rows, channelRow(&row))
	}
	for _, gateway := range services.PaymentGateways() {
		if gateway.Configured() {
			data.Importable = append(data.Importable, views.Option{Value: gateway.Name(), Label: gateway.Label()})
		}
	}

	p := r.page(ctx, "billing.admin.channels_title", false)
	p.Subtitle = p.T("billing.admin.channels_subtitle")

	return views.Render(ctx, http.StatusOK, views.AdminChannels(p, data))
}

// Create / Edit show the form: into the list's modal over htmx, as a page
// otherwise.
func (r *PaymentChannelController) Create(ctx http.Context) http.Response {
	form := views.ChannelForm{Active: true, SortOrder: "0", FeePercent: "0", Errors: map[string]string{}}

	return r.renderForm(ctx, http.StatusOK, "billing.admin.channel_create", form)
}

func (r *PaymentChannelController) renderForm(ctx http.Context, status int, titleKey string, form views.ChannelForm) http.Response {
	p := r.page(ctx, titleKey, true)
	form.Title, form.Providers, form.Groups = p.T(titleKey), providerOptions(), services.ChannelGroups()
	if views.IsHtmx(ctx) {
		return views.Render(ctx, status, views.AdminChannelForm(p, form))
	}

	return views.Render(ctx, status, views.AdminChannelPage(p, form))
}

func (r *PaymentChannelController) Edit(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	form := views.ChannelForm{
		ID: row.ID, Code: row.Code, Name: row.Name, Group: row.GroupName, Gateway: row.Gateway, GatewayCode: row.GatewayCode,
		FeeFlat: zeroBlank(row.FeeFlat), FeePercent: row.FeePercent, FeeMin: zeroBlank(row.FeeMin), FeeMax: zeroBlank(row.FeeMax),
		MinAmount: zeroBlank(row.MinAmount), MaxAmount: zeroBlank(row.MaxAmount),
		ExpiryMin: zeroBlank(uint64(row.ExpiryMin)), ExpiryMax: zeroBlank(uint64(row.ExpiryMax)),
		SortOrder: fmt.Sprint(row.SortOrder), Active: row.IsActive, Errors: map[string]string{},
	}
	if row.Description != nil {
		form.Description = *row.Description
	}
	if row.Icon != nil {
		form.Icon = *row.Icon
	}

	return r.renderForm(ctx, http.StatusOK, "billing.admin.channel_edit", form)
}

func zeroBlank(value uint64) string {
	if value == 0 {
		return ""
	}

	return fmt.Sprint(value)
}

// Store / Update save the form.
func (r *PaymentChannelController) Store(ctx http.Context) http.Response {
	return r.save(ctx, nil)
}

func (r *PaymentChannelController) Update(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.save(ctx, row)
}

func (r *PaymentChannelController) save(ctx http.Context, row *models.PaymentChannel) http.Response {
	input, errs := r.input(ctx)
	for field, key := range r.channels.Validate(input, row) {
		errs[field] = key
	}
	if len(errs) > 0 {
		titleKey := "billing.admin.channel_create"
		if row != nil {
			titleKey = "billing.admin.channel_edit"
		}
		form := r.postedForm(ctx, row)
		p := views.NewAdminPage(ctx)
		for field, key := range errs {
			form.Errors[field] = p.T(key)
		}
		return r.renderForm(ctx, http.StatusUnprocessableEntity, titleKey, form)
	}

	var err error
	action := "admin.channel_updated"
	if row == nil {
		row, err = r.channels.Create(input)
		action = "admin.channel_created"
	} else {
		previous := row.Gateway
		err = r.channels.Update(row, input)
		if previous != row.Gateway {
			action = "admin.channel_rerouted"
		}
	}
	if err != nil {
		facades.Log().Error(err.Error())
		appsupport.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/billing/channels")
	}
	r.log(ctx, action, row)
	appsupport.FlashSuccess(ctx, "billing.admin.channel_saved")

	return ctx.Response().Redirect(http.StatusFound, "/admin/billing/channels")
}

// Toggle switches a channel on or off; htmx swaps the row.
func (r *PaymentChannelController) Toggle(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	active := ctx.Request().Input("active") == "true"
	if err := r.channels.SetActive(row, active); err != nil {
		facades.Log().Error(err.Error())
		return views.RenderError(ctx, http.StatusInternalServerError)
	}
	action := "admin.channel_disabled"
	if active {
		action = "admin.channel_enabled"
	}
	r.log(ctx, action, row)

	return views.Render(ctx, http.StatusOK, views.ChannelRowItem(views.NewAdminPage(ctx), channelRow(row)))
}

// Destroy deletes a channel.
func (r *PaymentChannelController) Destroy(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err := r.channels.Delete(row); err != nil {
		facades.Log().Error(err.Error())
		appsupport.FlashError(ctx, "app.errors.server")
	} else {
		r.log(ctx, "admin.channel_deleted", row)
		appsupport.FlashSuccess(ctx, "billing.admin.channel_deleted")
	}

	return ctx.Response().Redirect(http.StatusFound, "/admin/billing/channels")
}

// Import pulls a gateway's channels we do not have yet.
func (r *PaymentChannelController) Import(ctx http.Context) http.Response {
	created, err := r.channels.Import(ctx.Request().Input("provider"))
	if err != nil {
		facades.Log().Error("import channels: " + err.Error())
		appsupport.FlashError(ctx, "billing.errors.gateway")
		return ctx.Response().Redirect(http.StatusFound, "/admin/billing/channels")
	}
	if err := services.Log(ctx, "admin.channels_imported", "payment_channel", nil, nil, map[string]any{"provider": ctx.Request().Input("provider"), "created": created}); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
	if created == 0 {
		appsupport.FlashSuccess(ctx, "billing.admin.channels_import_none")
	} else {
		appsupport.FlashSuccess(ctx, "billing.admin.channels_imported")
	}

	return ctx.Response().Redirect(http.StatusFound, "/admin/billing/channels")
}

func channelRow(row *models.PaymentChannel) views.ChannelRow {
	label := row.Gateway
	if gateway, ok := services.FindPaymentGateway(row.Gateway); ok {
		label = gateway.Label()
	}

	return views.ChannelRow{
		ID: row.ID, Code: row.Code, Name: row.Name, Group: row.GroupName, Fee: orDashText(services.ChannelFee(row)),
		Provider: label, ProviderCode: row.GatewayCode, Active: row.IsActive, Limits: channelLimits(row), Icon: deref(row.Icon),
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func channelLimits(row *models.PaymentChannel) string {
	switch {
	case row.MinAmount > 0 && row.MaxAmount > 0:
		return appsupport.FormatIDR(row.MinAmount) + " – " + appsupport.FormatIDR(row.MaxAmount)
	case row.MinAmount > 0:
		return "≥ " + appsupport.FormatIDR(row.MinAmount)
	case row.MaxAmount > 0:
		return "≤ " + appsupport.FormatIDR(row.MaxAmount)
	}

	return ""
}

func orDashText(value string) string {
	if value == "" {
		return "—"
	}

	return value
}

func providerOptions() []views.Option {
	var out []views.Option
	for _, gateway := range services.PaymentGateways() {
		out = append(out, views.Option{Value: gateway.Name(), Label: gateway.Label()})
	}

	return out
}

func (r *PaymentChannelController) input(ctx http.Context) (services.ChannelInput, map[string]string) {
	errs := map[string]string{}
	amount := func(field string) uint64 {
		raw := strings.ReplaceAll(strings.TrimSpace(ctx.Request().Input(field)), ".", "")
		if raw == "" {
			return 0
		}
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			errs[field] = "billing.errors.price"
		}
		return value
	}
	minutes := func(field string) int {
		raw := strings.TrimSpace(ctx.Request().Input(field))
		if raw == "" {
			return 0
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			errs["expiry_max"] = "billing.errors.channel_expiry"
		}
		return value
	}
	input := services.ChannelInput{
		Code: ctx.Request().Input("code"), Name: ctx.Request().Input("name"), Description: ctx.Request().Input("description"),
		Group: ctx.Request().Input("group"), Gateway: ctx.Request().Input("gateway"), GatewayCode: ctx.Request().Input("gateway_code"),
		FeeFlat: amount("fee_flat"), FeePercent: strings.ReplaceAll(strings.TrimSpace(ctx.Request().Input("fee_percent")), ",", "."),
		FeeMin: amount("fee_min"), FeeMax: amount("fee_max"),
		MinAmount: amount("min_amount"), MaxAmount: amount("max_amount"),
		ExpiryMin: minutes("expiry_min"), ExpiryMax: minutes("expiry_max"),
		Active: ctx.Request().Input("status") == "active",
	}
	input.SortOrder, _ = strconv.Atoi(ctx.Request().Input("sort_order"))
	if row, ok := r.find(ctx); ok && row.Icon != nil {
		input.Icon = *row.Icon // kept unless a new file is uploaded
	}
	if file, err := ctx.Request().File("icon"); err == nil && file != nil {
		if data, err := os.ReadFile(file.File()); err == nil && len(data) > 0 {
			input.IconUpload = data
		}
	}

	return input, errs
}

func (r *PaymentChannelController) postedForm(ctx http.Context, row *models.PaymentChannel) views.ChannelForm {
	form := views.ChannelForm{
		Code: ctx.Request().Input("code"), Name: ctx.Request().Input("name"), Description: ctx.Request().Input("description"),
		Group: ctx.Request().Input("group"), Gateway: ctx.Request().Input("gateway"), GatewayCode: ctx.Request().Input("gateway_code"),
		FeeFlat: ctx.Request().Input("fee_flat"), FeePercent: ctx.Request().Input("fee_percent"),
		FeeMin: ctx.Request().Input("fee_min"), FeeMax: ctx.Request().Input("fee_max"),
		MinAmount: ctx.Request().Input("min_amount"), MaxAmount: ctx.Request().Input("max_amount"),
		ExpiryMin: ctx.Request().Input("expiry_min"), ExpiryMax: ctx.Request().Input("expiry_max"),
		SortOrder: ctx.Request().Input("sort_order"), Active: ctx.Request().Input("status") == "active", Errors: map[string]string{},
	}
	if row != nil {
		form.ID, form.Code = row.ID, row.Code
		if row.Icon != nil {
			form.Icon = *row.Icon
		}
	}

	return form
}

func (r *PaymentChannelController) find(ctx http.Context) (*models.PaymentChannel, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("channel"), 10, 64)
	if err != nil {
		return nil, false
	}
	row, err := r.channels.Find(uint(id))

	return row, err == nil
}

func (r *PaymentChannelController) page(ctx http.Context, titleKey string, nested bool) *views.Page {
	p := views.NewAdminPage(ctx)
	p.Title = p.T(titleKey)
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}}
	if nested {
		p.Crumbs = append(p.Crumbs, views.Crumb{Label: p.T("billing.admin.channels_title"), Href: "/admin/billing/channels"})
	}
	p.Crumbs = append(p.Crumbs, views.Crumb{Label: p.Title})

	return p
}

func (r *PaymentChannelController) log(ctx http.Context, action string, row *models.PaymentChannel) {
	if err := services.Log(ctx, action, "payment_channel", &row.ID, nil, map[string]any{"code": row.Code, "provider": row.Gateway}); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
}
