package admin

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	appsupport "goravel/app/support"
	"goravel/app/views"
)

// BillingController is the admin side of billing (D25, feature "billing"):
// plans with their entitlements, the billing rules, subscriptions (grant
// or end by hand) and every invoice.
type BillingController struct {
	plans    *services.PlanService
	billing  *services.BillingService
	settings *services.SettingsService
}

func NewBillingController() *BillingController {
	return &BillingController{plans: services.NewPlanService(), billing: services.NewBillingService(), settings: services.NewSettingsService()}
}

// Plans lists the plans, the billing rules and the TriPay setup.
func (r *BillingController) Plans(ctx http.Context) http.Response {
	filter := services.PlanFilter{Status: ctx.Request().Query("status"), Query: strings.TrimSpace(ctx.Request().Query("q"))}
	if filter.Status != "active" && filter.Status != "archived" {
		filter.Status = ""
	}
	_, total := r.plans.List(filter, 1, 0)
	page, lastPage, offset, perPage := pageOf(ctx, total)
	plans, _ := r.plans.List(filter, perPage, offset)
	data := views.AdminPlansData{Status: filter.Status, Query: filter.Query,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/billing/plans", Query: url.Values{"status": {filter.Status}, "q": {filter.Query}}, PerPage: perPage}}
	for _, gateway := range services.PaymentGateways() {
		data.Gateways = append(data.Gateways, gatewayRow(gateway))
		data.AnyGateway = data.AnyGateway || gateway.Configured()
	}
	subscribers := r.plans.Subscribers(plans)
	for _, plan := range plans {
		data.Plans = append(data.Plans, views.AdminPlanRow{
			ID: plan.ID, Code: plan.Code, Name: plan.Name, Active: plan.IsActive, Default: plan.IsDefault,
			Monthly: priceOrDash(plan.PriceMonthly), Yearly: priceOrDash(plan.PriceYearly), Subscribers: subscribers[plan.ID],
		})
	}

	p := r.page(ctx, "billing.admin.plans_title", "")
	p.Subtitle = p.T("billing.admin.plans_subtitle")

	return views.Render(ctx, http.StatusOK, views.AdminPlans(p, data))
}

// CreatePlan / EditPlan show the form.
func (r *BillingController) CreatePlan(ctx http.Context) http.Response {
	form := views.PlanForm{Active: true, Errors: map[string]string{}, SortOrder: "0", Limits: map[string]string{}, Allows: map[string]string{}}

	return r.renderPlan(ctx, http.StatusOK, r.formPage(ctx, nil), form)
}

func (r *BillingController) EditPlan(ctx http.Context) http.Response {
	plan, ok := r.findPlan(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.renderPlan(ctx, http.StatusOK, r.formPage(ctx, plan), r.planForm(plan))
}

// renderPlan sends the form alone for the modal (htmx), or on its own page.
func (r *BillingController) renderPlan(ctx http.Context, status int, p *views.Page, form views.PlanForm) http.Response {
	if views.IsHtmx(ctx) {
		return views.Render(ctx, status, views.AdminPlanForm(p, form))
	}

	return views.Render(ctx, status, views.AdminPlanPage(p, form))
}

// StorePlan / UpdatePlan save the form (the code is fixed once created).
func (r *BillingController) StorePlan(ctx http.Context) http.Response {
	return r.savePlan(ctx, nil)
}

func (r *BillingController) UpdatePlan(ctx http.Context) http.Response {
	plan, ok := r.findPlan(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.savePlan(ctx, plan)
}

func (r *BillingController) savePlan(ctx http.Context, plan *models.Plan) http.Response {
	input, errs := r.planInput(ctx)
	for field, key := range r.plans.Validate(input, plan) {
		errs[field] = key
	}
	if len(errs) > 0 {
		p := r.formPage(ctx, plan)
		form := r.postedForm(ctx, plan)
		for field, key := range errs {
			form.Errors[field] = p.T(key)
		}
		return r.renderPlan(ctx, http.StatusUnprocessableEntity, p, form)
	}

	var err error
	action := "admin.plan_updated"
	if plan == nil {
		plan, err = r.plans.Create(input)
		action = "admin.plan_created"
	} else {
		err = r.plans.Update(plan, input)
	}
	if err != nil {
		facades.Log().Error(err.Error())
		appsupport.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/billing/plans")
	}
	r.log(ctx, action, "plan", &plan.ID, map[string]any{"code": plan.Code})
	appsupport.FlashSuccess(ctx, "billing.admin.plan_saved")

	return ctx.Response().Redirect(http.StatusFound, "/admin/billing/plans")
}

// Subscriptions lists teams with a subscription (newest change first).
func (r *BillingController) Subscriptions(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))
	builder := func() contractsorm.Query {
		b := facades.Orm().Query().Table("subscriptions s").Join("JOIN teams t ON t.id = s.team_id").Join("JOIN plans pl ON pl.id = s.plan_id")
		if query != "" {
			b = b.Where("LOWER(t.name) LIKE LOWER(?) ESCAPE '!'", "%"+appsupport.EscapeLike(query)+"%")
		}
		return b
	}
	total, err := builder().Count()
	if err != nil {
		return views.RenderFailure(ctx, "count rows", err)
	}
	page, lastPage, offset, perPage := pageOf(ctx, total)
	var rows []struct {
		TeamID   uint
		TeamName string
		PlanName string
		Period   string
		EndsAt   *carbon.DateTime
		Cancel   bool
		Canceled *carbon.DateTime
	}
	if err := builder().Select("s.team_id", "t.name AS team_name", "pl.name AS plan_name", "s.period", "s.ends_at", "s.cancel_at_period_end AS cancel", "s.canceled_at AS canceled").
		OrderByDesc("s.updated_at").Limit(perPage).Offset(offset).Get(&rows); err != nil {
		return views.RenderFailure(ctx, "get subscriptions", err)
	}

	data := views.AdminSubscriptionsData{Query: query, Plans: r.grantablePlans(),
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/billing/subscriptions", Query: url.Values{"q": {query}}, PerPage: perPage}}
	for _, row := range rows {
		state := services.SubscriptionState(&models.Subscription{
			Period: row.Period, EndsAt: row.EndsAt, CancelAtPeriodEnd: row.Cancel, CanceledAt: row.Canceled,
		})
		data.Rows = append(data.Rows, views.AdminSubscriptionRow{
			TeamID: row.TeamID, Team: row.TeamName, Plan: row.PlanName, Period: row.Period, State: state,
			EndsAt: appsupport.AdminStamp(row.EndsAt, "d-m-Y"), Cancel: row.Cancel,
		})
	}

	p := r.page(ctx, "billing.admin.subscriptions_title", "")
	p.Subtitle = p.T("billing.admin.subscriptions_subtitle")
	return views.Render(ctx, http.StatusOK, views.AdminSubscriptions(p, data))
}

// Grant gives a team a plan for some days (no payment).
func (r *BillingController) Grant(ctx http.Context) http.Response {
	team, ok := r.findTeam(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	planID, _ := strconv.ParseUint(ctx.Request().Input("plan"), 10, 64)
	days, _ := strconv.Atoi(ctx.Request().Input("days"))
	entry := services.NewAudit(ctx, "admin.billing_granted", "team", &team.ID, nil, map[string]any{"plan": planID, "days": days})
	if err := r.billing.Grant(team, uint(planID), days, entry.Record); err != nil {
		if !errors.Is(err, services.ErrBillingPlan) {
			facades.Log().Error("grant plan: " + err.Error())
		}
		appsupport.FlashError(ctx, "billing.admin.grant_invalid")
		return ctx.Response().Redirect(http.StatusFound, "/admin/billing/subscriptions")
	}
	entry.Emit()
	appsupport.FlashSuccess(ctx, "billing.admin.granted")

	return ctx.Response().Redirect(http.StatusFound, "/admin/billing/subscriptions")
}

// End stops a team's subscription now.
func (r *BillingController) End(ctx http.Context) http.Response {
	team, ok := r.findTeam(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	entry := services.NewAudit(ctx, "admin.billing_ended", "team", &team.ID, nil, nil)
	if err := r.billing.End(team, entry.Record); err != nil {
		appsupport.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/admin/billing/subscriptions")
	}
	entry.Emit()
	appsupport.FlashSuccess(ctx, "billing.admin.ended")

	return ctx.Response().Redirect(http.StatusFound, "/admin/billing/subscriptions")
}

// Invoices lists every invoice: status filter, number/team search.
func (r *BillingController) Invoices(ctx http.Context) http.Response {
	status := ctx.Request().Query("status")
	switch status {
	case models.InvoiceUnpaid, models.InvoicePaid, models.InvoiceExpired, models.InvoiceCanceled:
	default:
		status = ""
	}
	query := strings.TrimSpace(ctx.Request().Query("q"))
	builder := func() contractsorm.Query {
		// LEFT: an invoice outlives its team and keeps the name it was billed under.
		b := facades.Orm().Query().Table("invoices i").Join("LEFT JOIN teams t ON t.id = i.team_id")
		if status != "" {
			b = b.Where("i.status = ?", status)
		}
		if query != "" {
			like := "%" + appsupport.EscapeLike(query) + "%"
			b = b.Where("(LOWER(i.number) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE(t.name, i.team_name)) LIKE LOWER(?) ESCAPE '!')", like, like)
		}
		return b
	}
	total, err := builder().Count()
	if err != nil {
		return views.RenderFailure(ctx, "count rows", err)
	}
	page, lastPage, offset, perPage := pageOf(ctx, total)
	var rows []struct {
		models.Invoice
		BilledTeam string
	}
	if err := builder().Select("i.*", "COALESCE(t.name, i.team_name, '') AS billed_team").OrderByDesc("i.id").Limit(perPage).Offset(offset).Get(&rows); err != nil {
		return views.RenderFailure(ctx, "get rows", err)
	}

	data := views.AdminInvoicesData{Status: status, Query: query,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/billing/invoices", Query: url.Values{"status": {status}, "q": {query}}, PerPage: perPage}}
	for _, row := range rows {
		data.Rows = append(data.Rows, views.InvoiceRow{
			Number: row.Number, PlanName: row.PlanName, Period: row.Period, Status: row.Status,
			Amount: appsupport.FormatIDR(row.Amount), Created: appsupport.AdminStamp(row.CreatedAt, "d-m-Y H:i:s"),
			Team: row.BilledTeam, TeamURL: adminTeamURL(row.TeamID),
			URL: fmt.Sprintf("/admin/billing/invoices/%s", row.Number),
		})
	}

	p := r.page(ctx, "billing.admin.invoices_title", "")
	p.Subtitle = p.T("billing.admin.invoices_subtitle")
	return views.Render(ctx, http.StatusOK, views.AdminInvoices(p, data))
}

// invoiceEventsShown is how much of an invoice's history its page lists,
// newest first.
const invoiceEventsShown = 200

// Invoice shows one invoice, its gateway payment and every payment event.
func (r *BillingController) Invoice(ctx http.Context) http.Response {
	invoice, ok := r.findInvoice(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	teamName := deref(invoice.TeamName)
	if invoice.TeamID != nil {
		var team models.Team
		if err := facades.Orm().Query().Where("id", *invoice.TeamID).First(&team); err != nil {
			return views.RenderFailure(ctx, "first rows", err)
		}
		if team.ID != 0 {
			teamName = team.Name
		}
	}
	var events []models.PaymentEvent
	if err := facades.Orm().Query().Where("invoice_id", invoice.ID).OrderByDesc("id").Limit(invoiceEventsShown).Get(&events); err != nil {
		return views.RenderFailure(ctx, "get rows", err)
	}

	gateway, found := services.FindPaymentGateway(deref(invoice.Gateway))
	_, checks := gateway.(services.GatewayStatusChecker)
	data := views.AdminInvoiceData{
		ID: invoice.ID, Invoice: adminInvoiceRow(invoice), Team: teamName, TeamURL: adminTeamURL(invoice.TeamID),
		Gateway: deref(invoice.Gateway), Reference: deref(invoice.GatewayReference), MerchantRef: deref(invoice.GatewayMerchantRef),
		TxStatus: deref(invoice.GatewayStatus), Attempts: invoice.Attempts, CheckedAt: appsupport.AdminStamp(invoice.GatewayCheckedAt, "d-m-Y H:i:s"),
		Syncable:   found && checks && invoice.GatewayReference != nil,
		Payable:    invoice.Status == models.InvoiceUnpaid || invoice.Status == models.InvoiceExpired,
		Cancelable: invoice.Status == models.InvoiceUnpaid,
	}
	for _, event := range events {
		row := views.AdminPaymentEvent{
			At: appsupport.AdminStamp(event.CreatedAt, "d-m-Y H:i:s"), Source: event.Source, Outcome: event.Outcome,
			Status: deref(event.Status), Reference: deref(event.Reference), MerchantRef: deref(event.MerchantRef),
			IP: deref(event.IP), Message: deref(event.Message), Payload: deref(event.Payload),
		}
		if event.TotalAmount > 0 {
			row.Total = appsupport.FormatIDR(event.TotalAmount)
		}
		data.Events = append(data.Events, row)
	}

	p := views.NewAdminPage(ctx)
	p.Title = invoice.Number
	p.Subtitle = teamName
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("billing.admin.invoices_title"), Href: "/admin/billing/invoices"}, {Label: invoice.Number}}

	return views.Render(ctx, http.StatusOK, views.AdminInvoice(p, data))
}

// SyncInvoice asks the gateway where the invoice's payment stands and
// applies the answer (a lost callback).
func (r *BillingController) SyncInvoice(ctx http.Context) http.Response {
	invoice, ok := r.findInvoice(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	outcome, err := r.billing.SyncInvoice(invoice)
	switch {
	case err != nil:
		appsupport.FlashError(ctx, billingErrorKey(err))
	case outcome == services.PaymentOutcomePaid:
		appsupport.FlashSuccess(ctx, "billing.admin.synced_paid")
	default:
		appsupport.FlashSuccess(ctx, "billing.admin.synced")
	}

	return ctx.Response().Redirect(http.StatusFound, invoicePage(invoice))
}

// MarkInvoicePaid records money received outside the gateway; a reason is
// required for the audit trail.
func (r *BillingController) MarkInvoicePaid(ctx http.Context) http.Response {
	invoice, ok := r.findInvoice(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	reason := strings.TrimSpace(ctx.Request().Input("reason"))
	if reason == "" || utf8.RuneCountInString(reason) > 255 {
		appsupport.FlashError(ctx, "billing.admin.reason_required")
		return ctx.Response().Redirect(http.StatusFound, invoicePage(invoice))
	}
	outcome, err := r.billing.MarkPaidByHand(invoice, reason)
	if err != nil {
		appsupport.FlashError(ctx, billingErrorKey(err))
		return ctx.Response().Redirect(http.StatusFound, invoicePage(invoice))
	}
	r.log(ctx, "admin.invoice_marked_paid", "team", invoice.TeamID, map[string]any{"invoice": invoice.Number, "reason": reason})
	if outcome == services.PaymentOutcomeSuperseded {
		appsupport.FlashSuccess(ctx, "billing.admin.marked_superseded")
	} else {
		appsupport.FlashSuccess(ctx, "billing.admin.marked_paid")
	}

	return ctx.Response().Redirect(http.StatusFound, invoicePage(invoice))
}

// CancelInvoice closes an unpaid invoice.
func (r *BillingController) CancelInvoice(ctx http.Context) http.Response {
	invoice, ok := r.findInvoice(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	entry := services.NewAudit(ctx, "admin.invoice_canceled", "team", invoice.TeamID, nil, map[string]any{"invoice": invoice.Number})
	if err := r.billing.VoidInvoice(invoice, entry.Record); err != nil {
		appsupport.FlashError(ctx, billingErrorKey(err))
		return ctx.Response().Redirect(http.StatusFound, invoicePage(invoice))
	}
	entry.Emit()
	appsupport.FlashSuccess(ctx, "billing.admin.voided")

	return ctx.Response().Redirect(http.StatusFound, invoicePage(invoice))
}

// ---- helpers ----------------------------------------------------------------

func (r *BillingController) findInvoice(ctx http.Context) (*models.Invoice, bool) {
	var invoice models.Invoice
	if err := services.InvoiceByKey(facades.Orm().Query(), ctx.Request().Route("invoice")).FirstOrFail(&invoice); err != nil {
		return nil, false
	}

	return &invoice, true
}

func invoicePage(invoice *models.Invoice) string {
	return fmt.Sprintf("/admin/billing/invoices/%s", invoice.Number)
}

// billingErrorKey is the flash key of a billing refusal; a gateway failure
// reads as the generic gateway error.
func billingErrorKey(err error) string {
	switch {
	case errors.Is(err, services.ErrBillingInvoice):
		return err.Error()
	case errors.Is(err, services.ErrGatewayNotConfigured), errors.Is(err, services.ErrGatewayRequest), errors.Is(err, services.ErrGatewaySignature):
		return "billing.errors.gateway"
	}
	facades.Log().Error("billing: " + err.Error())

	return "billing.errors.gateway"
}

// adminInvoiceRow is the invoice's status list, in the panel's zone.
func adminInvoiceRow(invoice *models.Invoice) views.InvoiceRow {
	row := views.InvoiceRow{
		ID: invoice.ID, Number: invoice.Number, PlanName: invoice.PlanName, Period: invoice.Period, Kind: invoice.Kind,
		Status: invoice.Status, Amount: appsupport.FormatIDR(invoice.Amount),
		Created: appsupport.AdminStamp(invoice.CreatedAt, "d-m-Y H:i:s"), Due: appsupport.AdminStamp(invoice.DueAt, "d-m-Y H:i:s"),
		Paid: appsupport.AdminStamp(invoice.PaidAt, "d-m-Y H:i:s"), Method: deref(invoice.PaymentName),
		TxStatus: deref(invoice.GatewayStatus), TxExpires: appsupport.AdminStamp(invoice.TransactionExpiresAt, "d-m-Y H:i:s"),
	}
	if invoice.TotalAmount > 0 {
		row.Total, row.Fee = appsupport.FormatIDR(invoice.TotalAmount), appsupport.FormatIDR(invoice.FeeCustomer)
	}

	return row
}

func (r *BillingController) planInput(ctx http.Context) (services.PlanInput, map[string]string) {
	errs := map[string]string{}
	number := func(field string) uint64 {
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
	input := services.PlanInput{
		Code: ctx.Request().Input("code"), Name: ctx.Request().Input("name"), Description: ctx.Request().Input("description"),
		PriceMonthly: number("price_monthly"), PriceYearly: number("price_yearly"),
		Active: ctx.Request().Input("is_active") == "true", Default: ctx.Request().Input("is_default") == "true",
		Entitlements: services.PlanEntitlements{Limits: map[string]int{}, Allows: map[string]bool{}},
	}
	input.SortOrder, _ = strconv.Atoi(ctx.Request().Input("sort_order"))
	for _, key := range services.PlanLimitKeys {
		if raw := strings.TrimSpace(ctx.Request().Input("limit_" + key)); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				errs["limit_"+key] = "billing.errors.limit"
			}
			input.Entitlements.Limits[key] = value
		}
	}
	for _, key := range services.TeamCapabilities {
		switch ctx.Request().Input("allow_" + key) {
		case "yes":
			input.Entitlements.Allows[key] = true
		case "no":
			input.Entitlements.Allows[key] = false
		}
	}

	return input, errs
}

func (r *BillingController) planForm(plan *models.Plan) views.PlanForm {
	ent := r.plans.Entitlements(plan)
	form := views.PlanForm{
		ID: plan.ID, Code: plan.Code, Name: plan.Name, PriceMonthly: fmt.Sprint(plan.PriceMonthly), PriceYearly: fmt.Sprint(plan.PriceYearly),
		SortOrder: fmt.Sprint(plan.SortOrder), Active: plan.IsActive, Default: plan.IsDefault,
		Limits: map[string]string{}, Allows: map[string]string{}, Errors: map[string]string{},
	}
	if plan.Description != nil {
		form.Description = *plan.Description
	}
	for key, value := range ent.Limits {
		form.Limits[key] = fmt.Sprint(value)
	}
	for key, value := range ent.Allows {
		form.Allows[key] = map[bool]string{true: "yes", false: "no"}[value]
	}

	return form
}

func (r *BillingController) postedForm(ctx http.Context, plan *models.Plan) views.PlanForm {
	form := views.PlanForm{
		Code: ctx.Request().Input("code"), Name: ctx.Request().Input("name"), Description: ctx.Request().Input("description"),
		PriceMonthly: ctx.Request().Input("price_monthly"), PriceYearly: ctx.Request().Input("price_yearly"), SortOrder: ctx.Request().Input("sort_order"),
		Active: ctx.Request().Input("is_active") == "true", Default: ctx.Request().Input("is_default") == "true",
		Limits: map[string]string{}, Allows: map[string]string{}, Errors: map[string]string{},
	}
	if plan != nil {
		form.ID, form.Code = plan.ID, plan.Code
	}
	for _, key := range services.PlanLimitKeys {
		form.Limits[key] = ctx.Request().Input("limit_" + key)
	}
	for _, key := range services.TeamCapabilities {
		form.Allows[key] = ctx.Request().Input("allow_" + key)
	}

	return form
}

func (r *BillingController) grantablePlans() []views.Option {
	var out []views.Option
	for _, plan := range r.plans.All() {
		if !plan.IsDefault {
			out = append(out, views.Option{Value: fmt.Sprint(plan.ID), Label: plan.Name})
		}
	}

	return out
}

func (r *BillingController) findPlan(ctx http.Context) (*models.Plan, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("plan"), 10, 64)
	if err != nil {
		return nil, false
	}
	plan, err := r.plans.Find(uint(id))

	return plan, err == nil
}

func (r *BillingController) findTeam(ctx http.Context) (*models.Team, bool) {
	var team models.Team
	if err := facades.Orm().Query().Where("id", ctx.Request().Route("team")).FirstOrFail(&team); err != nil {
		return nil, false
	}

	return &team, true
}

func (r *BillingController) formPage(ctx http.Context, plan *models.Plan) *views.Page {
	title := "billing.admin.plan_create"
	if plan != nil {
		title = "billing.admin.plan_edit"
	}

	return r.page(ctx, title, "/admin/billing/plans")
}

func (r *BillingController) page(ctx http.Context, titleKey, parent string) *views.Page {
	p := views.NewAdminPage(ctx)
	p.Title = p.T(titleKey)
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}}
	if parent != "" {
		p.Crumbs = append(p.Crumbs, views.Crumb{Label: p.T("billing.admin.plans_title"), Href: parent})
	}
	p.Crumbs = append(p.Crumbs, views.Crumb{Label: p.Title})

	return p
}

func (r *BillingController) log(ctx http.Context, action, subject string, id *uint, props map[string]any) {
	if err := services.Log(ctx, action, subject, id, nil, props); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
}

// adminTeamURL links an invoice's team; none once the team is deleted.
func adminTeamURL(teamID *uint) string {
	if teamID == nil {
		return ""
	}
	return fmt.Sprintf("/admin/teams/%d", *teamID)
}

func pageOf(ctx http.Context, total int64) (page, lastPage, offset, perPage int) {
	return appsupport.Paginate(ctx, total)
}

func priceOrDash(price uint64) string {
	if price == 0 {
		return "—"
	}

	return appsupport.FormatIDR(price)
}
