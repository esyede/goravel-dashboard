package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// BillingController is a team's billing (D25, feature "billing"): the plan,
// plans to buy, invoices and paying them through TriPay. Owner only.
type BillingController struct {
	billing *services.BillingService
	plans   *services.PlanService
}

func NewBillingController() *BillingController {
	return &BillingController{billing: services.NewBillingService(), plans: services.NewPlanService()}
}

// Show is the billing page: current plan, plans for sale, invoices.
func (r *BillingController) Show(ctx http.Context) http.Response {
	team := support.Team(ctx)
	if !r.isOwner(ctx, team) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	period := ctx.Request().Query("period", models.PeriodMonthly)
	if period != models.PeriodYearly {
		period = models.PeriodMonthly
	}

	status := r.billing.Status(team)
	data := views.BillingData{Period: period, Status: r.statusView(team, status, support.Zone(ctx))}
	for _, plan := range r.plans.ForSale() {
		data.Plans = append(data.Plans, r.planCard(&plan, status, period))
	}
	data.InvoiceStatus = ctx.Request().Query("invoice_status")
	switch data.InvoiceStatus {
	case models.InvoiceUnpaid, models.InvoicePaid, models.InvoiceExpired, models.InvoiceCanceled:
	default:
		data.InvoiceStatus = ""
	}
	_, total := r.billing.InvoicePage(team, data.InvoiceStatus, 1, 0)
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	invoices, _ := r.billing.InvoicePage(team, data.InvoiceStatus, perPage, offset)
	data.InvoicePager = views.Pager{Page: page, LastPage: lastPage, Total: total, Base: billingPath(team), Query: url.Values{
		"invoice_status": {data.InvoiceStatus}, "period": {map[bool]string{true: "yearly", false: ""}[period == models.PeriodYearly]},
	}, PerPage: perPage}
	for _, invoice := range invoices {
		data.Invoices = append(data.Invoices, invoiceRow(team, &invoice, support.Zone(ctx)))
	}

	p := r.page(ctx, "billing.title")
	p.Subtitle = p.T("billing.subtitle")

	return views.Render(ctx, http.StatusOK, views.BillingPage(p, data))
}

// Trial starts the team's one free trial of a plan.
func (r *BillingController) Trial(ctx http.Context) http.Response {
	team := support.Team(ctx)
	err := r.billing.StartTrial(support.User(ctx), team, r.uintInput(ctx, "plan"))
	if err == nil {
		r.log(ctx, team, "billing.trial_started", nil)
		support.FlashSuccess(ctx, "billing.flash.trial_started")
	} else {
		r.flashError(ctx, err)
	}

	return ctx.Response().Redirect(http.StatusFound, billingPath(team))
}

// Checkout issues the invoice for a plan and period, or schedules a
// downgrade for the next renewal.
func (r *BillingController) Checkout(ctx http.Context) http.Response {
	team := support.Team(ctx)
	invoice, err := r.billing.Checkout(support.User(ctx), team, r.uintInput(ctx, "plan"), ctx.Request().Input("period"))
	switch {
	case err != nil:
		r.flashError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, billingPath(team))
	case invoice == nil:
		r.log(ctx, team, "billing.downgrade_scheduled", nil)
		support.FlashSuccess(ctx, "billing.flash.scheduled")
		return ctx.Response().Redirect(http.StatusFound, billingPath(team))
	}

	return ctx.Response().Redirect(http.StatusFound, invoicePath(team, invoice))
}

// Cancel stops renewing (the plan runs to the end of the period).
func (r *BillingController) Cancel(ctx http.Context) http.Response {
	return r.renewal(ctx, true)
}

// Resume renews again.
func (r *BillingController) Resume(ctx http.Context) http.Response {
	return r.renewal(ctx, false)
}

func (r *BillingController) renewal(ctx http.Context, cancel bool) http.Response {
	team := support.Team(ctx)
	if err := r.billing.CancelRenewal(support.User(ctx), team, cancel); err != nil {
		r.flashError(ctx, err)
	} else if cancel {
		r.log(ctx, team, "billing.renewal_canceled", nil)
		support.FlashSuccess(ctx, "billing.flash.canceled")
	} else {
		r.log(ctx, team, "billing.renewal_resumed", nil)
		support.FlashSuccess(ctx, "billing.flash.resumed")
	}

	return ctx.Response().Redirect(http.StatusFound, billingPath(team))
}

// Invoice is one invoice: pay it (choose a channel, then the instructions).
func (r *BillingController) Invoice(ctx http.Context) http.Response {
	team := support.Team(ctx)
	if !r.isOwner(ctx, team) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	invoice, ok := r.invoice(ctx, team)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	// The payment box polls just the status list: no shell, no channels.
	if ctx.Request().Query("part") == "status" {
		return views.Render(ctx, http.StatusOK, views.InvoiceStatus(views.NewBarePage(ctx), invoiceRow(team, invoice, support.Zone(ctx))))
	}

	data := views.InvoiceData{Invoice: invoiceRow(team, invoice, support.Zone(ctx)), Live: r.billing.TransactionLive(invoice)}
	if invoice.Status == models.InvoiceUnpaid && (!data.Live || ctx.Request().Query("change") == "1") {
		channels, err := r.billing.Channels(invoice)
		if err != nil {
			facades.Log().Error("billing channels: " + err.Error())
			data.ChannelsError = true
		}
		for _, channel := range channels {
			option := views.ChannelOption{Code: channel.Code, Name: channel.Name, Group: channel.GroupName, Fee: services.ChannelFee(&channel)}
			if channel.Icon != nil {
				option.Icon = *channel.Icon
			}
			data.Channels = append(data.Channels, option)
		}
		data.Choosing = true
	}
	if invoice.Instructions != nil {
		var steps []services.PaymentInstruction
		if json.Unmarshal([]byte(*invoice.Instructions), &steps) == nil {
			for _, block := range steps {
				data.Instructions = append(data.Instructions, views.InstructionBlock{Title: block.Title, Steps: block.Steps})
			}
		}
	}

	p := r.page(ctx, "billing.invoice.title")
	p.Title = invoice.Number
	p.Crumbs = []views.Crumb{{Label: p.T("billing.title"), Href: billingPath(team)}, {Label: invoice.Number}}

	return views.Render(ctx, http.StatusOK, views.InvoicePage(p, data))
}

// Pay opens the TriPay transaction with the chosen channel.
func (r *BillingController) Pay(ctx http.Context) http.Response {
	team := support.Team(ctx)
	invoice, ok := r.invoice(ctx, team)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err := r.billing.Pay(support.User(ctx), team, invoice, ctx.Request().Input("method")); err != nil {
		facades.Log().Error(fmt.Sprintf("billing pay %s: %v", invoice.Number, err))
		r.flashError(ctx, err)
	}

	return ctx.Response().Redirect(http.StatusFound, invoicePath(team, invoice))
}

// CancelInvoice withdraws an unpaid invoice.
func (r *BillingController) CancelInvoice(ctx http.Context) http.Response {
	team := support.Team(ctx)
	invoice, ok := r.invoice(ctx, team)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err := r.billing.CancelInvoice(support.User(ctx), team, invoice); err != nil {
		r.flashError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, invoicePath(team, invoice))
	}
	support.FlashSuccess(ctx, "billing.flash.invoice_canceled")

	return ctx.Response().Redirect(http.StatusFound, billingPath(team))
}

// GatewayCallback receives a payment gateway's status changes (POST
// /api/webhooks/{gateway}, no session; authenticated by the gateway's
// signature). It answers {"success": true} once handled, so the gateway
// stops retrying.
func (r *BillingController) GatewayCallback(ctx http.Context) http.Response {
	const maxBody = 1 << 20
	body, err := io.ReadAll(io.LimitReader(ctx.Request().Origin().Body, maxBody+1))
	if err != nil {
		return ctx.Response().Json(http.StatusBadRequest, map[string]any{"success": false})
	}
	if len(body) > maxBody {
		return ctx.Response().Json(http.StatusRequestEntityTooLarge, map[string]any{"success": false})
	}
	gateway := ctx.Request().Route("gateway")
	err = r.billing.HandleCallback(gateway, body, func(name string) string { return ctx.Request().Header(name) }, support.ClientIP(ctx))
	switch {
	case err == nil:
		return ctx.Response().Json(http.StatusOK, map[string]any{"success": true})
	case errors.Is(err, services.ErrBillingCallbackSignature):
		facades.Log().Warning(gateway + " callback: bad signature from " + support.ClientIP(ctx))
		return ctx.Response().Json(http.StatusUnauthorized, map[string]any{"success": false, "message": "invalid signature"})
	case errors.Is(err, services.ErrBillingCallbackUnknown):
		return ctx.Response().Json(http.StatusNotFound, map[string]any{"success": false, "message": "unknown invoice"})
	}
	facades.Log().Error(gateway + " callback: " + err.Error())

	return ctx.Response().Json(http.StatusUnprocessableEntity, map[string]any{"success": false})
}

func (r *BillingController) statusView(team *models.Team, status services.TeamBilling, zone *time.Location) views.BillingStatus {
	out := views.BillingStatus{State: status.State, CanTrial: status.CanTrial(), TrialDays: status.TrialDays}
	if status.Plan != nil {
		out.PlanName = status.Plan.Name
	}
	if sub := status.Subscription; sub != nil && status.State != services.BillingFree {
		out.EndsAt = support.StampTime(zone, sub.EndsAt, "d-m-Y")
		out.GraceEndsAt = support.StampTime(zone, status.GraceEndsAt, "d-m-Y")
		out.Period = sub.Period
		out.CancelAtPeriodEnd = sub.CancelAtPeriodEnd
		if sub.StartsAt != nil && sub.EndsAt != nil {
			starts, ends := sub.StartsAt.StdTime(), sub.EndsAt.StdTime()
			total := max(ends.Sub(starts), time.Second)
			left := min(max(time.Until(ends), 0), total)
			out.HasPeriod = true
			out.DaysLeft = int((left + 24*time.Hour - time.Second) / (24 * time.Hour))
			out.PeriodUsed = int((total - left) * 100 / total)
		}
	}
	if status.NextPlan != nil {
		out.NextPlan = status.NextPlan.Name
	}
	if open := r.openInvoice(team); open != nil {
		row := invoiceRow(team, open, zone)
		out.Open = &row
	}

	return out
}

func (r *BillingController) openInvoice(team *models.Team) *models.Invoice {
	for _, invoice := range r.billing.Invoices(team, 5) {
		if invoice.Status == models.InvoiceUnpaid {
			return &invoice
		}
	}

	return nil
}

func (r *BillingController) planCard(plan *models.Plan, status services.TeamBilling, period string) views.PlanCard {
	ent := r.plans.Entitlements(plan)
	card := views.PlanCard{
		ID: plan.ID, Name: plan.Name, Price: plan.Price(period), Period: period,
		Current:  status.State != services.BillingFree && status.Plan != nil && status.Plan.ID == plan.ID,
		CanTrial: status.CanTrial(), Limits: ent.Limits, Allows: ent.Allows,
	}
	if plan.Description != nil {
		card.Description = *plan.Description
	}
	if plan.Price(period) > 0 {
		card.PriceLabel = support.FormatIDR(plan.Price(period))
	}
	if status.Subscription != nil && (status.State == services.BillingActive || status.State == services.BillingGrace) && status.Plan != nil {
		card.Downgrade = !card.Current && plan.Price(period) > 0 && monthly(plan, period) < monthly(status.Plan, status.Subscription.Period)
	}

	return card
}

func monthly(plan *models.Plan, period string) uint64 {
	if period == models.PeriodYearly {
		return plan.PriceYearly / 12
	}

	return plan.PriceMonthly
}

func invoiceRow(team *models.Team, invoice *models.Invoice, zone *time.Location) views.InvoiceRow {
	row := views.InvoiceRow{
		ID: invoice.ID, Number: invoice.Number, PlanName: invoice.PlanName, Period: invoice.Period, Kind: invoice.Kind,
		Status: invoice.Status, Amount: support.FormatIDR(invoice.Amount), URL: invoicePath(team, invoice),
		Created: support.StampTime(zone, invoice.CreatedAt, "d-m-Y H:i:s"), Due: support.StampTime(zone, invoice.DueAt, "d-m-Y H:i:s"),
		Paid: support.StampTime(zone, invoice.PaidAt, "d-m-Y H:i:s"),
	}
	if invoice.TotalAmount > 0 {
		row.Total = support.FormatIDR(invoice.TotalAmount)
		row.Fee = support.FormatIDR(invoice.FeeCustomer)
	}
	row.Method, row.PayCode, row.CheckoutURL, row.QrURL = deref(invoice.PaymentName), deref(invoice.PayCode), deref(invoice.CheckoutURL), deref(invoice.QrURL)
	row.TxStatus = deref(invoice.GatewayStatus)
	row.TxExpires = support.StampTime(zone, invoice.TransactionExpiresAt, "d-m-Y H:i:s")

	return row
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func billingPath(team *models.Team) string {
	return fmt.Sprintf("/teams/%d/billing", team.ID)
}

func invoicePath(team *models.Team, invoice *models.Invoice) string {
	return fmt.Sprintf("/teams/%d/billing/invoices/%s", team.ID, invoice.Number)
}

func (r *BillingController) isOwner(ctx http.Context, team *models.Team) bool {
	user := support.User(ctx)
	return user != nil && team != nil && team.OwnerID == user.ID
}

func (r *BillingController) invoice(ctx http.Context, team *models.Team) (*models.Invoice, bool) {
	invoice, err := r.billing.Invoice(team, ctx.Request().Route("invoice"))

	return invoice, err == nil
}

func (r *BillingController) uintInput(ctx http.Context, key string) uint {
	id, _ := strconv.ParseUint(ctx.Request().Input(key), 10, 64)
	return uint(id)
}

// flashError shows a billing error key, or the generic one.
func (r *BillingController) flashError(ctx http.Context, err error) {
	for _, known := range []error{
		services.ErrBillingForbidden, services.ErrBillingPlan, services.ErrBillingTrialUsed, services.ErrBillingInvoice,
		services.ErrBillingChannel, services.ErrBillingAttempts, services.ErrBillingNotSubscribed,
	} {
		if errors.Is(err, known) {
			support.FlashError(ctx, known.Error())
			return
		}
	}
	if errors.Is(err, services.ErrGatewayNotConfigured) || errors.Is(err, services.ErrGatewayRequest) {
		support.FlashError(ctx, "billing.errors.gateway")
		return
	}
	facades.Log().Error("billing: " + err.Error())
	support.FlashError(ctx, "app.errors.server")
}

func (r *BillingController) log(ctx http.Context, team *models.Team, action string, props map[string]any) {
	if err := services.Log(ctx, action, "team", &team.ID, &team.ID, props); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
}

func (r *BillingController) page(ctx http.Context, titleKey string) *views.Page {
	p := views.NewPage(ctx)
	p.Title = p.T(titleKey)
	p.Crumbs = []views.Crumb{{Label: p.T("billing.title")}}

	return p
}
