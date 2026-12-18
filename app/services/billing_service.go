package services

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// Billing (D25): prepaid subscriptions per team, paid through invoices with
// any configured payment gateway (payment_gateway.go; no card on file, so
// every period is an invoice the owner pays).
//
//   - A team without a live subscription is on the default plan (free).
//   - A trial gives a paid plan for billing.trial_days, once per owner.
//   - A paid period ends at ends_at; billing.renewal_days before that a
//     renewal invoice is issued; after the end the plan keeps working for
//     billing.grace_days, then the team falls back to the default plan.
//     Data is never touched, only the entitlements change.
//   - Upgrading starts a new period when paid (no proration); downgrading
//     takes effect at the next renewal.
//   - Only the team owner manages billing.

// Billing states of a team.
const (
	BillingFree     = "free"
	BillingTrialing = "trialing"
	BillingActive   = "active"
	BillingGrace    = "grace"
)

var (
	ErrBillingForbidden     = errors.New("billing.errors.forbidden")
	ErrBillingPlan          = errors.New("billing.errors.plan_unavailable")
	ErrBillingTrialUsed     = errors.New("billing.errors.trial_used")
	ErrBillingInvoice       = errors.New("billing.errors.invoice_closed")
	ErrBillingChannel       = errors.New("billing.errors.channel")
	ErrBillingAttempts      = errors.New("billing.errors.too_many_attempts")
	ErrBillingNoChange      = errors.New("billing.errors.no_change")
	ErrBillingNotSubscribed = errors.New("billing.errors.not_subscribed")
)

// MaxPaymentAttempts caps the gateway transactions one invoice may open.
const MaxPaymentAttempts = 10

// TeamBilling is a team's billing situation.
type TeamBilling struct {
	State        string
	Plan         *models.Plan // effective plan (nil: no default plan exists)
	Subscription *models.Subscription
	NextPlan     *models.Plan // scheduled downgrade
	GraceEndsAt  *carbon.DateTime
	TrialDays    int
	TrialUsed    bool
}

// CanTrial reports whether the team may start its one trial.
func (b TeamBilling) CanTrial() bool {
	return b.TrialDays > 0 && !b.TrialUsed && b.State == BillingFree
}

type BillingService struct {
	plans *PlanService
}

func NewBillingService() *BillingService {
	return &BillingService{plans: NewPlanService()}
}

func billingDays(key string) int {
	return NewSettingsService().Int(nil, "billing."+key)
}

// subscriptionOf loads the team's subscription row (nil = never had one).
func subscriptionOf(team *models.Team) *models.Subscription {
	var row models.Subscription
	if err := facades.Orm().Query().Where("team_id", team.ID).First(&row); err != nil || row.ID == 0 {
		return nil
	}

	return &row
}

// lockedSubscription loads the team's subscription inside tx with a row
// lock, so concurrent writers (webhook, cron, owner, admin) serialise. The
// team row is locked first, every time: a team without a subscription waits
// on the same lock as one with it, and every billing writer takes the two
// in the same order.
func lockedSubscription(tx orm.Query, teamID uint) (*models.Subscription, error) {
	if err := lockTeam(tx, teamID); err != nil {
		return nil, err
	}
	var row models.Subscription
	if err := tx.Where("team_id", teamID).LockForUpdate().First(&row); err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}

	return &row, nil
}

// mutateSubscription re-reads the subscription under a lock, lets change
// edit it, then saves it in the same transaction. change gets nil when the
// team never had one; returning a nil subscription skips the save.
func (r *BillingService) mutateSubscription(teamID uint, change func(sub *models.Subscription) (*models.Subscription, error)) error {
	return r.mutateSubscriptionIn(teamID, func(_ orm.Query, sub *models.Subscription) (*models.Subscription, error) {
		return change(sub)
	})
}

// mutateSubscriptionIn is mutateSubscription for a change that writes more
// rows in the same transaction.
func (r *BillingService) mutateSubscriptionIn(teamID uint, change func(tx orm.Query, sub *models.Subscription) (*models.Subscription, error)) error {
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		sub, err := lockedSubscription(tx, teamID)
		if err != nil {
			return err
		}
		sub, err = change(tx, sub)
		if err != nil || sub == nil {
			return err
		}
		if sub.ID == 0 {
			return tx.Create(sub)
		}

		return tx.Save(sub)
	})
	if err != nil {
		return err
	}
	ForgetBillingCache()

	return nil
}

// SubscriptionState is a subscription's state (lists that already hold the
// row; Status costs queries per team).
func SubscriptionState(sub *models.Subscription) string {
	return subscriptionState(sub)
}

// subscriptionState derives a subscription's state from its dates.
func subscriptionState(sub *models.Subscription) string {
	return subscriptionStateWithGrace(sub, billingDays("grace_days"))
}

func subscriptionStateWithGrace(sub *models.Subscription, grace int) string {
	if sub == nil || sub.EndsAt == nil || sub.CanceledAt != nil {
		return BillingFree
	}
	now := carbon.Now()
	if now.Lt(sub.EndsAt.Carbon) {
		if sub.Period == models.PeriodTrial {
			return BillingTrialing
		}
		return BillingActive
	}
	// Grace is for renewals that are late, not for a plan the owner chose
	// to end: a cancelled one stops at the end of its period.
	if sub.Period != models.PeriodTrial && !sub.CancelAtPeriodEnd && now.Lt(sub.EndsAt.Copy().AddDays(grace)) {
		return BillingGrace
	}

	return BillingFree
}

// Status is the team's billing situation.
func (r *BillingService) Status(team *models.Team) TeamBilling {
	sub := subscriptionOf(team)
	out := TeamBilling{State: subscriptionState(sub), Subscription: sub, TrialDays: billingDays("trial_days")}
	if out.TrialDays > 0 && (sub == nil || sub.TrialUsedAt == nil) {
		out.TrialUsed = ownerUsedTrial(team)
	}
	if sub != nil {
		out.TrialUsed = out.TrialUsed || sub.TrialUsedAt != nil
		if sub.EndsAt != nil && sub.Period != models.PeriodTrial && !sub.CancelAtPeriodEnd {
			out.GraceEndsAt = carbon.NewDateTime(sub.EndsAt.Copy().AddDays(billingDays("grace_days")))
		}
		if sub.NextPlanID != nil {
			out.NextPlan, _ = r.plans.Find(*sub.NextPlanID)
		}
	}
	if out.State != BillingFree {
		out.Plan, _ = r.plans.Find(sub.PlanID)
	}
	if out.Plan == nil {
		out.Plan = r.plans.Default()
	}

	return out
}

// owner guards every billing action: only the team owner.
func owner(actor *models.User, team *models.Team) error {
	if actor == nil || team == nil || team.OwnerID != actor.ID {
		return ErrBillingForbidden
	}

	return nil
}

// PeriodEnd is start + one period, landing on the anchor day (the day of
// the month the subscription started) when that month has it. Without the
// anchor a period started on the 31st would end on the 28th after
// February and stay there for every later renewal.
func PeriodEnd(start *carbon.Carbon, period string, anchorDay int) *carbon.Carbon {
	end := start.Copy().AddMonthNoOverflow()
	if period == models.PeriodYearly {
		end = start.Copy().AddYearNoOverflow()
	}
	if anchorDay > end.Day() {
		end = end.SetDay(min(anchorDay, end.DaysInMonth()))
	}

	return end
}

// monthlyEquivalent compares plans across periods.
func monthlyEquivalent(plan *models.Plan, period string) uint64 {
	if period == models.PeriodYearly {
		return plan.PriceYearly / 12
	}

	return plan.PriceMonthly
}

// StartTrial puts the team on plan for billing.trial_days, once per owner.
func (r *BillingService) StartTrial(actor *models.User, team *models.Team, planID uint) error {
	if err := owner(actor, team); err != nil {
		return err
	}
	plan, err := r.sellable(planID)
	if err != nil {
		return err
	}

	return r.mutateSubscriptionIn(team.ID, func(tx orm.Query, sub *models.Subscription) (*models.Subscription, error) {
		status := TeamBilling{State: subscriptionState(sub), TrialDays: billingDays("trial_days"), TrialUsed: sub != nil && sub.TrialUsedAt != nil}
		if !status.CanTrial() {
			return nil, ErrBillingTrialUsed
		}
		// One trial per owner, not per team: a new team after deleting the
		// old one gets none. Claimed in this transaction, so two of the
		// owner's teams cannot both start one.
		now := carbon.Now()
		claimed, err := tx.Table("users").Where("id", team.OwnerID).WhereNull("trial_used_at").
			Update("trial_used_at", carbon.NewDateTime(now))
		if err != nil {
			return nil, fmt.Errorf("record trial: %w", err)
		}
		if claimed.RowsAffected == 0 {
			return nil, ErrBillingTrialUsed
		}
		if sub == nil {
			sub = &models.Subscription{TeamID: team.ID}
		}
		sub.PlanID, sub.Period = plan.ID, models.PeriodTrial
		sub.StartsAt = carbon.NewDateTime(now)
		sub.EndsAt = carbon.NewDateTime(now.Copy().AddDays(status.TrialDays))
		sub.TrialUsedAt = carbon.NewDateTime(now)
		r.resetPeriod(sub)

		return sub, nil
	})
}

// ownerUsedTrial reports whether the team's owner already had a trial on
// any team.
func ownerUsedTrial(team *models.Team) bool {
	used, err := facades.Orm().Query().Table("users").Where("id", team.OwnerID).WhereNotNull("trial_used_at").Exists()

	return err == nil && used
}

// Checkout starts buying plan for period. It returns the invoice to pay,
// or nil when the change was only scheduled (a downgrade at renewal).
func (r *BillingService) Checkout(actor *models.User, team *models.Team, planID uint, period string) (*models.Invoice, error) {
	if err := owner(actor, team); err != nil {
		return nil, err
	}
	if period != models.PeriodMonthly && period != models.PeriodYearly {
		return nil, ErrBillingPlan
	}
	plan, err := r.sellable(planID)
	if err != nil {
		return nil, err
	}
	if plan.Price(period) == 0 {
		return nil, ErrBillingPlan
	}

	grace := billingDays("grace_days")
	var invoice *models.Invoice
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		sub, err := lockedSubscription(tx, team.ID)
		if err != nil {
			return err
		}
		kind, due := models.InvoiceNew, carbon.Now().AddDays(7)
		if state := subscriptionStateWithGrace(sub, grace); state == BillingActive || state == BillingGrace {
			if sub.PlanID == plan.ID {
				kind = models.InvoiceRenewal
				due = sub.EndsAt.Copy().AddDays(grace)
				if due.Lt(carbon.Now()) {
					due = carbon.Now().AddDays(1)
				}
			} else {
				var current models.Plan
				if err := tx.Where("id", sub.PlanID).First(&current); err != nil {
					return err
				}
				if current.ID != 0 && monthlyEquivalent(plan, period) < monthlyEquivalent(&current, sub.Period) {
					sub.NextPlanID, sub.NextPeriod, sub.CancelAtPeriodEnd = &plan.ID, &period, false
					if err := tx.Save(sub); err != nil {
						return err
					}
					return cancelOpenInvoicesIn(tx, team, 0)
				}
			}
		}
		var open models.Invoice
		if err := tx.Where("team_id", team.ID).Where("status", models.InvoiceUnpaid).OrderByDesc("id").First(&open); err != nil {
			return err
		}
		if open.ID != 0 && open.PlanID == plan.ID && open.Period == period && open.Kind == kind {
			invoice = &open
			return nil
		}
		if err := cancelOpenInvoicesIn(tx, team, 0); err != nil {
			return err
		}
		invoice, err = r.issueWith(tx, team, plan, period, kind, due, &actor.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if invoice == nil {
		ForgetBillingCache()
	}

	return invoice, nil
}

// lockBilling serialises writers of a team's billing (see lockedSubscription).
func lockBilling(tx orm.Query, teamID uint) error {
	_, err := lockedSubscription(tx, teamID)

	return err
}

// lockTeam takes the team row's lock inside tx (seat counts, billing).
func lockTeam(tx orm.Query, teamID uint) error {
	var team models.Team

	return tx.Where("id", teamID).LockForUpdate().First(&team)
}

// CancelRenewal stops renewing: the plan runs to the end of the period.
// Resume undoes it.
func (r *BillingService) CancelRenewal(actor *models.User, team *models.Team, cancel bool) error {
	if err := owner(actor, team); err != nil {
		return err
	}
	err := r.mutateSubscription(team.ID, func(sub *models.Subscription) (*models.Subscription, error) {
		if state := subscriptionState(sub); state != BillingActive && state != BillingGrace {
			return nil, ErrBillingNotSubscribed
		}
		sub.CancelAtPeriodEnd = cancel
		if cancel {
			sub.NextPlanID, sub.NextPeriod = nil, nil
		}
		return sub, nil
	})
	if err != nil {
		return err
	}
	if cancel {
		r.cancelOpenInvoices(team, 0)
	}

	return nil
}

// Invoices lists the team's invoices, newest first.
func (r *BillingService) Invoices(team *models.Team, limit int) []models.Invoice {
	var rows []models.Invoice
	_ = facades.Orm().Query().Where("team_id", team.ID).OrderByDesc("id").Limit(limit).Get(&rows)

	return rows
}

// InvoicePage is one page of the team's invoices, newest first, optionally
// by status, and the total of that filter.
func (r *BillingService) InvoicePage(team *models.Team, status string, limit, offset int) ([]models.Invoice, int64) {
	query := func() orm.Query {
		q := facades.Orm().Query().Model(&models.Invoice{}).Where("team_id", team.ID)
		if status != "" {
			q = q.Where("status", status)
		}
		return q
	}
	total, _ := query().Count()
	var rows []models.Invoice
	_ = query().OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

// Invoice loads one of the team's invoices.
// Invoice is a team's invoice by its number, or by its id (links made
// before invoice URLs carried the number).
func (r *BillingService) Invoice(team *models.Team, key string) (*models.Invoice, error) {
	var row models.Invoice
	if err := InvoiceByKey(facades.Orm().Query(), key).Where("team_id", team.ID).FirstOrFail(&row); err != nil {
		return nil, ErrBillingInvoice
	}

	return &row, nil
}

// CancelInvoice withdraws an unpaid invoice (a payment that still arrives
// is honoured by the callback).
func (r *BillingService) CancelInvoice(actor *models.User, team *models.Team, invoice *models.Invoice) error {
	if err := owner(actor, team); err != nil {
		return err
	}
	result, err := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).
		Where("team_id", team.ID).Where("status", models.InvoiceUnpaid).Update("status", models.InvoiceCanceled)
	if err != nil {
		return err
	}
	if result.RowsAffected == 0 {
		return ErrBillingInvoice
	}
	return nil
}

// Channels are the payment channels a member can pay the invoice with
// (active, gateway configured, limits fit).
func (r *BillingService) Channels(invoice *models.Invoice) ([]models.PaymentChannel, error) {
	if len(ConfiguredGateways()) == 0 {
		return nil, ErrGatewayNotConfigured
	}

	return NewChannelService().Payable(invoice.Amount), nil
}

// Pay opens a payment for the invoice with a payment channel (our code),
// through the gateway the channel is routed to. A live payment on the same
// channel is reused; another channel replaces it.
func (r *BillingService) Pay(actor *models.User, team *models.Team, invoice *models.Invoice, channelCode string) error {
	if err := owner(actor, team); err != nil {
		return err
	}
	if invoice.Status != models.InvoiceUnpaid || invoice.TeamID == nil || *invoice.TeamID != team.ID {
		return ErrBillingInvoice
	}
	pending := invoice.PendingPaymentGateway != nil
	code := orFallback(deref(invoice.PendingPaymentChannel), channelCode)
	channel, err := NewChannelService().FindByCode(code)
	if pending && errors.Is(err, ErrChannelNotFound) {
		channel = &models.PaymentChannel{Code: code, Name: code}
		err = nil
	}
	if err != nil || (!pending && (!channel.IsActive || !ChannelAccepts(channel, invoice.Amount))) {
		return ErrBillingChannel
	}
	if !pending && r.TransactionLive(invoice) && deref(invoice.PaymentMethod) == channel.Code {
		return nil
	}
	if !pending && invoice.Attempts >= MaxPaymentAttempts {
		return ErrBillingAttempts
	}
	gateway, found := FindPaymentGateway(orFallback(deref(invoice.PendingPaymentGateway), channel.Gateway))
	if !found || !gateway.Configured() {
		return ErrBillingChannel
	}
	gatewayName := gateway.Name()
	attempt := invoice.Attempts
	if !pending {
		attempt++
	}
	merchantRef := fmt.Sprintf("%s-%d", invoice.Number, attempt)
	if !pending {
		if err := facades.Orm().Transaction(func(tx orm.Query) error {
			claimed, err := tx.Model(&models.Invoice{}).Where("id", invoice.ID).
				Where("status", models.InvoiceUnpaid).Where("attempts", invoice.Attempts).WhereNull("pending_payment_gateway").
				Update(map[string]any{"attempts": attempt, "pending_payment_gateway": gatewayName, "pending_payment_channel": channel.Code,
					"gateway_checked_at": carbon.NewDateTime(carbon.Now())})
			if err != nil {
				return fmt.Errorf("claim payment attempt: %w", err)
			}
			if claimed.RowsAffected == 0 {
				return ErrBillingInvoice
			}
			return tx.Create(&models.PaymentAttempt{InvoiceID: invoice.ID, MerchantRef: merchantRef, Attempt: attempt, Gateway: gatewayName})
		}); err != nil {
			return err
		}
		invoice.Attempts = attempt
	}
	claim := func(query orm.Query) orm.Query {
		return query.Model(&models.Invoice{}).Where("id", invoice.ID).
			Where("attempts", attempt).Where("pending_payment_gateway", gatewayName)
	}
	record := newPaymentRecord(gatewayName, PaymentSourceCheckout)
	record.invoiceID, record.merchantRef, record.message = &invoice.ID, merchantRef, channel.Code
	var payment *Payment
	if pending {
		recovery, ok := gateway.(gatewayPaymentRecovery)
		if !ok {
			return ErrGatewayRequest
		}
		payment, err = recovery.PaymentByMerchantRef(merchantRef)
	} else {
		payment, err = gateway.CreatePayment(PaymentRequest{
			Channel: channel.GatewayCode, MerchantRef: merchantRef, Amount: invoice.Amount,
			CustomerName: orFallback(actor.Name, actor.Email), CustomerEmail: actor.Email,
			ItemSKU: invoice.Period, ItemName: invoice.PlanName + " (" + invoice.Period + ")",
			CallbackURL: GatewayCallbackURL(gatewayName), ExpiresIn: channel.ExpiryMax,
			ReturnURL: support.Link(fmt.Sprintf("/teams/%d/billing/invoices/%s", team.ID, invoice.Number), ""),
		})
	}
	if err != nil {
		if !pending && (errors.Is(err, ErrGatewayRejected) || errors.Is(err, ErrGatewayNotConfigured)) {
			if _, clearErr := claim(facades.Orm().Query()).Update(map[string]any{"pending_payment_gateway": nil, "pending_payment_channel": nil}); clearErr != nil {
				return clearErr
			}
		}
		record.message = channel.Code + ": " + err.Error()
		record.save()
		return err
	}
	if payment == nil || payment.Reference == "" {
		return ErrGatewayRequest
	}

	if payment.Status == PaymentPaid {
		// Keep the claim until the paid amount and the invoice have been settled.
		recovered := *invoice
		recovered.Gateway, recovered.GatewayReference, recovered.GatewayMerchantRef = &gatewayName, &payment.Reference, &merchantRef
		outcome, err := r.SyncInvoice(&recovered)
		if err != nil {
			return err
		}
		if outcome != PaymentOutcomePaid && outcome != PaymentOutcomeRepeated && outcome != PaymentOutcomeSuperseded {
			return ErrBillingInvoice
		}
		return nil
	}
	instructions, _ := json.Marshal(payment.Instructions)
	text, status := string(instructions), orFallback(payment.Status, PaymentPending)
	invoice.Gateway, invoice.GatewayReference, invoice.GatewayMerchantRef, invoice.GatewayStatus = &gatewayName, &payment.Reference, &merchantRef, &status
	invoice.PaymentMethod, invoice.PaymentName = &channel.Code, &channel.Name
	invoice.PayCode, invoice.CheckoutURL, invoice.QrURL = optional(payment.PayCode), optional(payment.CheckoutURL), optional(payment.QrURL)
	invoice.FeeCustomer, invoice.TotalAmount = payment.FeeCustomer, invoice.Amount+payment.FeeCustomer
	invoice.Instructions = &text
	record.reference, record.status, record.totalAmount = payment.Reference, status, invoice.TotalAmount
	invoice.TransactionExpiresAt = nil
	if payment.ExpiresAt > 0 {
		invoice.TransactionExpiresAt = carbon.NewDateTime(carbon.FromTimestamp(payment.ExpiresAt))
	}
	// Only the payment columns, and only while unpaid: a full Save of this
	// row could undo a callback that marked it paid meanwhile.
	saved := false
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		recorded, err := claim(tx).Where("status", models.InvoiceUnpaid).
			Update(map[string]any{
				"gateway": invoice.Gateway, "gateway_reference": invoice.GatewayReference, "gateway_merchant_ref": invoice.GatewayMerchantRef,
				"gateway_status": invoice.GatewayStatus, "payment_method": invoice.PaymentMethod, "payment_name": invoice.PaymentName,
				"pay_code": invoice.PayCode, "checkout_url": invoice.CheckoutURL, "qr_url": invoice.QrURL,
				"fee_customer": invoice.FeeCustomer, "total_amount": invoice.TotalAmount, "instructions": invoice.Instructions,
				"transaction_expires_at": invoice.TransactionExpiresAt, "gateway_checked_at": nil, "pending_payment_gateway": nil, "pending_payment_channel": nil,
			})
		if err != nil || recorded.RowsAffected == 0 {
			return err
		}
		saved = true
		_, err = tx.Model(&models.PaymentAttempt{}).Where("merchant_ref", merchantRef).
			Update("reference", payment.Reference)
		return err
	})
	if err != nil {
		return fmt.Errorf("save invoice payment: %w", err)
	}
	if !saved {
		// Paid or canceled while the gateway answered: its transaction stays
		// open there, and a payment on it still finds the invoice by number.
		facades.Log().Warning(fmt.Sprintf("payment %s opened for invoice %s, no longer unpaid", payment.Reference, invoice.Number))
		record.outcome = PaymentOutcomeIgnored
		record.save()
		return ErrBillingInvoice
	}
	record.outcome = PaymentOutcomeOpened
	record.save()
	return nil
}

// TransactionLive reports whether the invoice has a payable payment.
func (r *BillingService) TransactionLive(invoice *models.Invoice) bool {
	return invoice.GatewayReference != nil && deref(invoice.GatewayStatus) == PaymentPending &&
		(invoice.TransactionExpiresAt == nil || invoice.TransactionExpiresAt.Gt(carbon.Now()))
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

// HandleCallback processes a gateway's callback (its signature is checked
// by the gateway) and records it with the caller's ip. A payment is
// applied once (the invoice is claimed atomically) and always recorded,
// even for an invoice cancelled meanwhile: the money was received
// (markPaid decides whether it applies).
func (r *BillingService) HandleCallback(gatewayName string, body []byte, header func(string) string, ip string) error {
	gateway, ok := FindPaymentGateway(gatewayName)
	if !ok {
		return ErrBillingCallbackUnknown
	}
	event, err := gateway.ParseCallback(body, header)
	record := newPaymentRecord(gatewayName, PaymentSourceCallback)
	record.ip = ip
	if errors.Is(err, ErrGatewaySignature) {
		record.outcome = PaymentOutcomeSignature
		record.save()
		return ErrBillingCallbackSignature
	}
	if err != nil {
		record.outcome, record.message = PaymentOutcomeInvalid, "invalid callback envelope"
		record.save()
		return err
	}
	if event == nil { // another event type: acknowledged, nothing to do
		record.outcome = PaymentOutcomeIgnored
		record.save()
		return nil
	}
	err = r.settle(gatewayName, event, record)
	if err != nil && !isCallbackRefusal(err) {
		record.outcome, record.message = PaymentOutcomeFailed, err.Error()
	}
	record.save()

	return err
}

// settle applies what the gateway reported about a payment to its invoice
// (a callback or a status check), noting the outcome on record.
func (r *BillingService) settle(gatewayName string, event *PaymentEvent, record *paymentRecord) error {
	record.describe(event)
	invoice, err := r.invoiceForEvent(gatewayName, event)
	if err != nil {
		return err
	}
	if invoice == nil {
		record.outcome = PaymentOutcomeUnknown
		return ErrBillingCallbackUnknown
	}
	record.invoiceID = &invoice.ID

	if (event.Status == PaymentFailed || event.Status == PaymentExpired) &&
		deref(invoice.PendingPaymentGateway) == gatewayName &&
		event.MerchantRef == fmt.Sprintf("%s-%d", invoice.Number, invoice.Attempts) {
		_, err := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).
			Where("attempts", invoice.Attempts).Where("pending_payment_gateway", gatewayName).
			Update(map[string]any{"pending_payment_gateway": nil, "pending_payment_channel": nil})
		if err != nil {
			return err
		}
		record.outcome = PaymentOutcomeClosed
		return nil
	}

	switch event.Status {
	case PaymentPaid:
		if event.TotalAmount < event.FeeCustomer || event.TotalAmount-event.FeeCustomer != invoice.Amount {
			facades.Log().Error(fmt.Sprintf("%s payment %s: paid %d (fee %d) for invoice %s of %d", gatewayName, event.Reference, event.TotalAmount, event.FeeCustomer, invoice.Number, invoice.Amount))
			record.outcome = PaymentOutcomeAmount
			// The gateway's word is kept, so the reconcile run stops asking
			// about (and re-alerting on) this payment.
			if _, err := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).
				Where("status <> ?", models.InvoicePaid).Where("gateway_reference", event.Reference).
				Update("gateway_status", event.Status); err != nil {
				return err
			}
			return ErrBillingCallbackAmount
		}
		outcome, err := r.markPaid(invoice, gatewayName, event, record)
		if err != nil {
			return err
		}
		record.outcome = outcome
		if outcome == PaymentOutcomeUnknown {
			return ErrBillingCallbackUnknown
		}
	case PaymentExpired, PaymentFailed, PaymentRefund:
		if deref(invoice.GatewayReference) != event.Reference {
			record.outcome = PaymentOutcomeIgnored
			return nil
		}
		// A paid invoice keeps its PAID unless the gateway refunds it: an
		// expiry or failure arriving late must not mask the payment.
		// The reference is checked again in the update: a new checkout may
		// have replaced the payment since the invoice was loaded.
		query := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).Where("gateway_reference", event.Reference)
		if event.Status != PaymentRefund {
			query = query.Where("status <> ?", models.InvoicePaid)
		}
		if _, err := query.Update("gateway_status", event.Status); err != nil {
			return err
		}
		record.outcome = PaymentOutcomeClosed
		if event.Status == PaymentRefund {
			facades.Log().Warning(fmt.Sprintf("%s refund %s for invoice %s: adjust the subscription by hand", gatewayName, event.Reference, invoice.Number))
			record.outcome = PaymentOutcomeRefunded
		}
	case PaymentPending:
		record.outcome = PaymentOutcomePending
	default:
		record.outcome = PaymentOutcomeIgnored
	}

	return nil
}

var (
	ErrBillingCallbackSignature = errors.New("billing.callback_signature")
	ErrBillingCallbackUnknown   = errors.New("billing.callback_unknown")
	ErrBillingCallbackAmount    = errors.New("billing.callback_amount")
)

// invoiceForEvent finds the invoice by our merchant ref ("<number>-<n>",
// any attempt) or by the gateway's reference.
func (r *BillingService) invoiceForEvent(gatewayName string, event *PaymentEvent) (*models.Invoice, error) {
	if event.Reference == "" {
		return nil, nil
	}
	query := facades.Orm().Query()
	var invoice models.Invoice
	var attempt models.PaymentAttempt
	lookup := query.Where("gateway", gatewayName).Where("reference", event.Reference)
	if event.MerchantRef != "" {
		lookup = query.Where("merchant_ref", event.MerchantRef)
	}
	if err := lookup.First(&attempt); err != nil {
		return nil, err
	}
	if attempt.ID != 0 {
		if attempt.Gateway != gatewayName || (attempt.Reference != nil && *attempt.Reference != event.Reference) {
			return nil, nil
		}
		if err := query.Where("id", attempt.InvoiceID).FirstOrFail(&invoice); err != nil {
			return nil, err
		}
		return &invoice, nil
	}
	if event.MerchantRef != "" {
		if err := query.Where("gateway", gatewayName).Where("reference", event.Reference).First(&attempt); err != nil {
			return nil, err
		}
		if attempt.ID != 0 {
			return nil, nil // This reference belongs to a different merchant attempt.
		}
	}
	if err := query.Where("gateway", gatewayName).Where("gateway_reference", event.Reference).First(&invoice); err != nil {
		return nil, err
	}
	if invoice.ID != 0 {
		return &invoice, nil
	}
	end := strings.LastIndexByte(event.MerchantRef, '-')
	if end <= 0 {
		return nil, nil
	}
	number := event.MerchantRef[:end]
	index, err := strconv.Atoi(event.MerchantRef[end+1:])
	if err != nil || index <= 0 {
		return nil, nil
	}
	if err := query.Where("number", number).First(&invoice); err != nil {
		return nil, err
	}
	if invoice.ID == 0 || (invoice.Attempts != 0 && index > invoice.Attempts) {
		return nil, nil
	}
	tracked, err := query.Model(&models.PaymentAttempt{}).Where("invoice_id", invoice.ID).Where("attempt <= ?", index).Exists()
	if err != nil || tracked {
		return nil, err
	}
	return &invoice, nil
}

// markPaid claims the invoice as paid once, then extends the subscription.
// Locks are taken as Checkout takes them (billing, then the invoice), and
// before any plain read, so MySQL's snapshot sees what the lock holders
// committed. It returns what came of the payment (a PaymentOutcome*).
func (r *BillingService) markPaid(invoice *models.Invoice, gatewayName string, event *PaymentEvent, record *paymentRecord) (string, error) {
	paidAt := carbon.Now()
	if event.PaidAt > 0 {
		paidAt = carbon.FromTimestamp(event.PaidAt)
	}
	outcome := PaymentOutcomeRepeated
	notificationsEnabled := FeatureEnabled(nil, FeatureNotifications)
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		persist := func() error {
			record.outcome = outcome
			return record.persist(tx)
		}
		if invoice.TeamID == nil {
			facades.Log().Warning(fmt.Sprintf("%s callback %s: invoice %s was paid after its team was deleted; refund it", gatewayName, event.Reference, invoice.Number))
			outcome = PaymentOutcomeOrphaned
			return persist()
		}
		teamID := *invoice.TeamID
		if err := lockBilling(tx, teamID); err != nil {
			return err
		}
		var prior models.Invoice
		if err := tx.Where("id", invoice.ID).LockForUpdate().First(&prior); err != nil {
			return err
		}
		if event.MerchantRef != "" {
			var attempt models.PaymentAttempt
			if err := tx.Where("merchant_ref", event.MerchantRef).LockForUpdate().First(&attempt); err != nil {
				return err
			}
			if attempt.ID != 0 {
				if attempt.Gateway != gatewayName || (attempt.Reference != nil && *attempt.Reference != event.Reference) {
					outcome = PaymentOutcomeUnknown
					return persist()
				}
				if attempt.Reference == nil {
					if _, err := tx.Model(&models.PaymentAttempt{}).Where("id", attempt.ID).Update("reference", event.Reference); err != nil {
						return err
					}
				}
			}
		}
		if prior.Status == models.InvoicePaid {
			// A different gateway reference means a second payment (another
			// channel) reached us: money to refund by hand.
			if deref(prior.GatewayReference) != event.Reference || deref(prior.Gateway) != gatewayName {
				facades.Log().Error(fmt.Sprintf("%s callback %s: invoice %s was already paid by %s; refund the duplicate payment", gatewayName, event.Reference, invoice.Number, deref(prior.GatewayReference)))
				outcome = PaymentOutcomeDuplicate
			}
			return persist()
		}
		result, err := tx.Model(&models.Invoice{}).Where("id", invoice.ID).Where("status <> ?", models.InvoicePaid).Update(map[string]any{
			"status": models.InvoicePaid, "paid_at": carbon.NewDateTime(paidAt), "gateway": gatewayName, "gateway_status": PaymentPaid,
			"gateway_reference": event.Reference, "fee_customer": event.FeeCustomer, "total_amount": event.TotalAmount,
			"pending_payment_gateway": nil, "pending_payment_channel": nil,
		})
		if err != nil {
			return err
		}
		if result.RowsAffected == 0 {
			return persist()
		}
		if err := tx.Where("id", invoice.ID).First(invoice); err != nil {
			return err
		}
		// The money is recorded either way, but a withdrawn invoice paid
		// after a newer one must not undo that one's plan (D25).
		if prior.Status == models.InvoiceCanceled || prior.Status == models.InvoiceExpired {
			newer, err := tx.Model(&models.Invoice{}).Where("team_id", teamID).Where("status", models.InvoicePaid).
				Where("id > ?", invoice.ID).Exists()
			if err != nil {
				return err
			}
			if newer {
				facades.Log().Warning(fmt.Sprintf("%s callback %s: %s invoice %s paid after a newer paid invoice; not applied, refund it", gatewayName, event.Reference, prior.Status, invoice.Number))
				outcome = PaymentOutcomeSuperseded
				return persist()
			}
		}
		var team models.Team
		if err := tx.Where("id", teamID).FirstOrFail(&team); err != nil {
			return err
		}
		outcome = PaymentOutcomePaid
		if err := r.apply(tx, &team, invoice); err != nil {
			return err
		}

		if err := cancelOpenInvoicesIn(tx, &team, invoice.ID); err != nil {
			return err
		}
		if err := recordPaidNotice(tx, &team, invoice, notificationsEnabled); err != nil {
			return err
		}
		return persist()
	})
	if err != nil {
		return "", fmt.Errorf("apply payment: %w", err)
	}
	record.persisted = true
	if outcome == PaymentOutcomePaid {
		ForgetBillingCache()
		if err := deliverBillingMail(&invoice.ID); err != nil {
			facades.Log().Error("billing mail will be retried: " + err.Error())
		}
	}

	return outcome, nil
}

// apply extends or switches the subscription for a paid invoice: a renewal
// (or the same paid plan) continues from the current end; anything else
// starts a new period now.
func (r *BillingService) apply(tx orm.Query, team *models.Team, invoice *models.Invoice) error {
	sub, err := lockedSubscription(tx, team.ID)
	if err != nil {
		return err
	}
	state := subscriptionState(sub)
	if sub == nil {
		sub = &models.Subscription{TeamID: team.ID}
	}
	start := carbon.Now()
	continuing := (state == BillingActive || state == BillingGrace) && (invoice.Kind == models.InvoiceRenewal || sub.PlanID == invoice.PlanID)
	if continuing && sub.EndsAt != nil {
		start = sub.EndsAt.Copy()
	} else {
		sub.StartsAt = carbon.NewDateTime(start)
	}
	sub.PlanID, sub.Period = invoice.PlanID, invoice.Period
	anchor := start.Day()
	if continuing && sub.StartsAt != nil {
		anchor = sub.StartsAt.Day()
	}
	sub.EndsAt = carbon.NewDateTime(PeriodEnd(start, invoice.Period, anchor))
	sub.CancelAtPeriodEnd, sub.CanceledAt = false, nil
	r.resetPeriod(sub)
	if sub.ID == 0 {
		return tx.Create(sub)
	}

	return tx.Save(sub)
}

// Grant gives a team a plan for days without payment (admin; support cases).
// audit, when given, is written in the same transaction.
func (r *BillingService) Grant(team *models.Team, planID uint, days int, audit Audit) error {
	plan, err := r.plans.Find(planID)
	if err != nil || plan.IsDefault {
		return ErrBillingPlan
	}
	if days < 1 || days > 3660 {
		return ErrBillingPlan
	}
	return r.mutateSubscriptionIn(team.ID, func(tx orm.Query, sub *models.Subscription) (*models.Subscription, error) {
		if err := audited(tx, audit); err != nil {
			return nil, err
		}
		if sub == nil {
			sub = &models.Subscription{TeamID: team.ID}
		}
		start := carbon.Now()
		if subscriptionState(sub) != BillingFree && sub.PlanID == plan.ID && sub.EndsAt != nil && sub.EndsAt.Gt(start) {
			start = sub.EndsAt.Copy()
		} else {
			sub.StartsAt = carbon.NewDateTime(start)
		}
		sub.PlanID = plan.ID
		if sub.Period == "" || sub.Period == models.PeriodTrial {
			sub.Period = models.PeriodMonthly
		}
		sub.EndsAt = carbon.NewDateTime(start.Copy().AddDays(days))
		sub.CancelAtPeriodEnd, sub.CanceledAt = false, nil
		r.resetPeriod(sub)

		return sub, nil
	})
}

// End stops a team's subscription now (admin): the default plan applies at
// once, without grace. audit, when given, is written in the same transaction.
func (r *BillingService) End(team *models.Team, audit Audit) error {
	err := r.mutateSubscriptionIn(team.ID, func(tx orm.Query, sub *models.Subscription) (*models.Subscription, error) {
		if sub == nil || subscriptionState(sub) == BillingFree {
			return nil, ErrBillingNotSubscribed
		}
		if err := audited(tx, audit); err != nil {
			return nil, err
		}
		now := carbon.NewDateTime(carbon.Now())
		sub.CanceledAt, sub.EndedNotifiedAt = now, now
		return sub, nil
	})
	if err != nil {
		return err
	}
	r.cancelOpenInvoices(team, 0)

	return nil
}

// audited writes an action's audit row through its transaction, if any.
func audited(tx orm.Query, audit Audit) error {
	if audit == nil {
		return nil
	}

	return audit(tx)
}

// sellable loads a plan a team may buy or trial.
func (r *BillingService) sellable(planID uint) (*models.Plan, error) {
	plan, err := r.plans.Find(planID)
	if err != nil || !plan.IsActive || plan.IsDefault || (plan.PriceMonthly == 0 && plan.PriceYearly == 0) {
		return nil, ErrBillingPlan
	}

	return plan, nil
}

// resetPeriod clears what belongs to the previous period.
func (r *BillingService) resetPeriod(sub *models.Subscription) {
	sub.NextPlanID, sub.NextPeriod = nil, nil
	sub.ReminderStage, sub.EndedNotifiedAt, sub.CanceledAt = 0, nil, nil
}

// openInvoice is the team's unpaid invoice (of a kind, "" = any).
func (r *BillingService) openInvoice(team *models.Team, kind string) *models.Invoice {
	return openInvoiceIn(facades.Orm().Query(), team, kind)
}

func openInvoiceIn(tx orm.Query, team *models.Team, kind string) *models.Invoice {
	query := tx.Where("team_id", team.ID).Where("status", models.InvoiceUnpaid)
	if kind != "" {
		query = query.Where("kind", kind)
	}
	var row models.Invoice
	if err := query.OrderByDesc("id").First(&row); err != nil || row.ID == 0 {
		return nil
	}

	return &row
}

// cancelOpenInvoices cancels the team's unpaid invoices except keep.
func (r *BillingService) cancelOpenInvoices(team *models.Team, keep uint) {
	if err := cancelOpenInvoicesIn(facades.Orm().Query(), team, keep); err != nil {
		facades.Log().Error(err.Error())
	}
}

// cancelOpenInvoicesIn is cancelOpenInvoices through query (a transaction).
func cancelOpenInvoicesIn(query orm.Query, team *models.Team, keep uint) error {
	if _, err := query.Model(&models.Invoice{}).Where("team_id", team.ID).Where("status", models.InvoiceUnpaid).
		Where("id <> ?", keep).Update("status", models.InvoiceCanceled); err != nil {
		return fmt.Errorf("cancel invoices: %w", err)
	}

	return nil
}

// issue creates an unpaid invoice (prices copied in).
func (r *BillingService) issue(team *models.Team, plan *models.Plan, period, kind string, due *carbon.Carbon, by *uint) (*models.Invoice, error) {
	return r.issueWith(facades.Orm().Query(), team, plan, period, kind, due, by)
}

// issueWith creates the invoice through query (a transaction or not).
func (r *BillingService) issueWith(query orm.Query, team *models.Team, plan *models.Plan, period, kind string, due *carbon.Carbon, by *uint) (*models.Invoice, error) {
	// A number drawn twice would fail the insert, and with it the caller's
	// transaction: draw again while it is taken.
	number := ""
	for range 5 {
		random := make([]byte, 3)
		_, _ = rand.Read(random)
		// No separators: a double-click selects the whole number.
		number = fmt.Sprintf("INV%s%s", carbon.Now().Format("Ymd"), strings.ToUpper(hex.EncodeToString(random)))
		taken, err := query.Model(&models.Invoice{}).Where("number", number).Exists()
		if err != nil {
			return nil, fmt.Errorf("check invoice number: %w", err)
		}
		if !taken {
			break
		}
	}
	row := models.Invoice{
		Number: number,
		TeamID: &team.ID, TeamName: &team.Name, PlanID: plan.ID, PlanName: plan.Name, Period: period, Kind: kind,
		Status: models.InvoiceUnpaid, Amount: plan.Price(period), DueAt: carbon.NewDateTime(due), CreatedBy: by,
	}
	if err := query.Create(&row); err != nil {
		return nil, fmt.Errorf("create invoice: %w", err)
	}

	return &row, nil
}

func optional(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}

func orFallback(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}

	return value
}

// formatDate is the date shown in a billing message to user (their zone).
func formatDate(user *models.User, at *carbon.DateTime) string {
	return support.FormatTime(support.MemberZone(user.Timezone), at, "d-m-Y")
}

// InvoiceByKey narrows a query to the invoice a URL names: by number, or by
// id when the key is all digits.
func InvoiceByKey(query orm.Query, key string) orm.Query {
	if id, err := strconv.ParseUint(key, 10, 64); err == nil {
		return query.Where("id", id)
	}

	return query.Where("number", key)
}
