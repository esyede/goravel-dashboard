package services

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// Payment events: gateway status changes for an invoice (callbacks,
// status checks, payments opened at checkout, admin settlements) is kept in
// payment_events with what billing made of it, so a disputed payment can be
// traced after the logs rotate. A lost callback is caught by asking the
// gateway (SyncInvoice, and the heartbeat's reconcile).

// Where a payment event came from.
const (
	PaymentSourceCallback = "callback"
	PaymentSourceSync     = "sync"
	PaymentSourceCheckout = "checkout"
	PaymentSourceAdmin    = "admin"
)

// What billing made of a payment event.
const (
	PaymentOutcomeOpened     = "opened"     // a checkout opened a payment at the gateway
	PaymentOutcomePaid       = "paid"       // the invoice is paid
	PaymentOutcomeSuperseded = "superseded" // a closed invoice paid after a newer one: refund it
	PaymentOutcomeDuplicate  = "duplicate"  // already paid by another payment: refund this one
	PaymentOutcomeRepeated   = "repeated"   // the payment that paid it, reported again
	PaymentOutcomePending    = "pending"
	PaymentOutcomeClosed     = "closed" // expired or failed at the gateway
	PaymentOutcomeRefunded   = "refunded"
	PaymentOutcomeOrphaned   = "orphaned" // the invoice's team was deleted before the payment landed: refund it
	PaymentOutcomeIgnored    = "ignored"
	PaymentOutcomeUnknown    = "unknown"
	PaymentOutcomeAmount     = "amount"
	PaymentOutcomeSignature  = "signature"
	PaymentOutcomeInvalid    = "invalid"
	PaymentOutcomeFailed     = "failed" // the gateway or the server failed
)

// ManualGateway is the gateway of an invoice an admin marked paid by hand.
const ManualGateway = "manual"

const reconcileBatch = 20

// paymentRecord is a payment_events row being put together.
type paymentRecord struct {
	gateway, source, outcome string
	invoiceID                *uint
	reference, merchantRef   string
	status, message, ip      string
	persisted                bool
	totalAmount              uint64
}

func newPaymentRecord(gateway, source string) *paymentRecord {
	return &paymentRecord{gateway: gateway, source: source, outcome: PaymentOutcomeFailed}
}

func (r *paymentRecord) describe(event *PaymentEvent) {
	if event.Reference != "" {
		r.reference = event.Reference
	}
	r.merchantRef, r.status, r.totalAmount = event.MerchantRef, event.Status, event.TotalAmount
}

// save stores the row. Failures are logged, never surfaced: the payment
// was already handled.
func (r *paymentRecord) save() {
	if !r.persisted {
		if err := r.persist(facades.Orm().Query()); err != nil {
			facades.Log().Error("payment event not recorded: " + err.Error())
		}
	}
}

func (r *paymentRecord) persist(query orm.Query) error {
	row := models.PaymentEvent{
		Gateway: clip(r.gateway, 30), Source: r.source, InvoiceID: r.invoiceID,
		Reference: optional(clip(r.reference, 100)), MerchantRef: optional(clip(r.merchantRef, 60)),
		Status: optional(clip(r.status, 20)), TotalAmount: r.totalAmount, Outcome: r.outcome,
		Message: optional(clip(r.message, 255)), IP: optional(clip(r.ip, 45)),
	}
	return query.Create(&row)
}

// clip cuts text to max bytes on a character boundary; invalid UTF-8 (a
// raw body) is replaced so every database takes it.
func clip(text string, max int) string {
	text = strings.ToValidUTF8(text, "�")
	if len(text) <= max {
		return text
	}
	end := max
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end]
}

// isCallbackRefusal reports whether err is an answer about the payment
// (unknown invoice, wrong amount) rather than a failure.
func isCallbackRefusal(err error) bool {
	return errors.Is(err, ErrBillingCallbackUnknown) || errors.Is(err, ErrBillingCallbackAmount)
}

// SyncInvoice asks the gateway where the invoice's current payment stands
// and applies the answer as its callback would have: it catches a lost
// callback. It returns what billing made of it (a PaymentOutcome*).
func (r *BillingService) SyncInvoice(invoice *models.Invoice) (string, error) {
	gateway, found := FindPaymentGateway(deref(invoice.Gateway))
	if !found || invoice.GatewayReference == nil {
		return "", ErrBillingInvoice
	}
	checker, ok := gateway.(GatewayStatusChecker)
	if !ok {
		return "", ErrBillingInvoice
	}
	if !gateway.Configured() {
		return "", ErrGatewayNotConfigured
	}
	if _, err := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).Where("gateway_reference", *invoice.GatewayReference).
		Update("gateway_checked_at", carbon.NewDateTime(carbon.Now())); err != nil {
		return "", fmt.Errorf("note payment check: %w", err)
	}
	record := newPaymentRecord(gateway.Name(), PaymentSourceSync)
	record.invoiceID, record.reference = &invoice.ID, *invoice.GatewayReference
	event, _, err := checker.Transaction(*invoice.GatewayReference)
	if err != nil {
		record.message = err.Error()
		record.save()
		return "", err
	}
	if event == nil || event.Reference != *invoice.GatewayReference {
		record.message = "gateway returned a different reference"
		record.save()
		return "", ErrGatewayRequest
	}
	if event.MerchantRef == "" {
		event.MerchantRef = deref(invoice.GatewayMerchantRef)
	}
	err = r.settle(gateway.Name(), event, record)
	if err != nil && !isCallbackRefusal(err) {
		record.outcome, record.message = PaymentOutcomeFailed, err.Error()
	}
	record.save()
	if err != nil && !isCallbackRefusal(err) {
		return "", err
	}

	return record.outcome, nil
}

// MarkPaidByHand records a payment an admin received outside the gateway
// (an unpaid or expired invoice). It returns PaymentOutcomePaid, or
// PaymentOutcomeSuperseded when a newer invoice already set the plan.
func (r *BillingService) MarkPaidByHand(invoice *models.Invoice, reason string) (string, error) {
	if invoice.Status != models.InvoiceUnpaid && invoice.Status != models.InvoiceExpired {
		return "", ErrBillingInvoice
	}
	amount := invoice.Amount
	// Unique per invoice: (gateway, gateway_reference) is a unique key.
	reference := ManualGateway + ":" + invoice.Number
	record := newPaymentRecord(ManualGateway, PaymentSourceAdmin)
	record.invoiceID, record.status, record.totalAmount = &invoice.ID, PaymentPaid, amount
	record.message = reason
	outcome, err := r.markPaid(invoice, ManualGateway, &PaymentEvent{Reference: reference, TotalAmount: amount}, record)
	if err != nil {
		return "", err
	}
	if outcome != PaymentOutcomePaid && outcome != PaymentOutcomeSuperseded {
		return "", ErrBillingInvoice
	}

	return outcome, nil
}

// VoidInvoice cancels an unpaid invoice (admin). A payment it opened stays
// open at the gateway; paying it still settles the invoice. audit, when
// given, is written in the same transaction.
func (r *BillingService) VoidInvoice(invoice *models.Invoice, audit Audit) error {
	return facades.Orm().Transaction(func(tx orm.Query) error {
		result, err := tx.Model(&models.Invoice{}).Where("id", invoice.ID).
			Where("status", models.InvoiceUnpaid).Update("status", models.InvoiceCanceled)
		if err != nil {
			return fmt.Errorf("cancel invoice: %w", err)
		}
		if result.RowsAffected == 0 {
			return ErrBillingInvoice
		}

		return audited(tx, audit)
	})
}

func (r *BillingService) reconcilePending() int {
	now := carbon.Now()
	before := carbon.NewDateTime(now.Copy().SubMinutes(15))
	var invoices []models.Invoice
	if err := facades.Orm().Query().Where("status", models.InvoiceUnpaid).WhereNotNull("pending_payment_gateway").
		Where("(gateway_checked_at IS NULL OR gateway_checked_at < ?)", before).
		OrderBy("gateway_checked_at").OrderBy("id").Limit(5).Get(&invoices); err != nil {
		facades.Log().Error("billing run: unconfirmed payments: " + err.Error())
		return 0
	}
	checked := 0
	for i := range invoices {
		invoice := &invoices[i]
		claimed, err := facades.Orm().Query().Model(&models.Invoice{}).
			Where("id", invoice.ID).Where("attempts", invoice.Attempts).
			Where("status", models.InvoiceUnpaid).WhereNotNull("pending_payment_gateway").
			Where("(gateway_checked_at IS NULL OR gateway_checked_at < ?)", before).
			Update("gateway_checked_at", carbon.NewDateTime(now))
		if err != nil {
			facades.Log().Error("billing run: claim payment reconciliation: " + err.Error())
			continue
		}
		if claimed.RowsAffected == 0 {
			continue
		}
		if invoice.TeamID == nil {
			continue
		}
		team, actor := billingTeam(*invoice.TeamID)
		if team != nil && actor != nil && r.Pay(actor, team, invoice, "") == nil {
			checked++
		}
	}
	return checked
}

// reconcile asks the gateway about open payments whose callback may have
// been lost: opened a while ago, not asked about lately, from the last week.
func (r *BillingService) reconcile() int {
	now := carbon.Now()
	var open []models.Invoice
	if err := facades.Orm().Query().WhereNull("pending_payment_gateway").WhereNotNull("gateway_reference").Where("gateway_status", PaymentPending).
		Where("status <> ?", models.InvoicePaid).
		// Opened in the last week (a renewal may be paid well after it was
		// raised), not just now, and not asked about lately.
		Where("updated_at > ?", carbon.NewDateTime(now.Copy().SubDays(7))).
		Where("updated_at < ?", carbon.NewDateTime(now.Copy().SubMinutes(10))).
		Where("(gateway_checked_at IS NULL OR gateway_checked_at < ?)", carbon.NewDateTime(now.Copy().SubMinutes(15))).
		// Least recently asked first, so a long backlog takes turns.
		OrderByRaw("COALESCE(gateway_checked_at, created_at)").OrderBy("id").
		Limit(reconcileBatch).Get(&open); err != nil {
		facades.Log().Error(fmt.Sprintf("billing run: open payments: %v", err))
		return 0
	}
	checked := 0
	for i := range open {
		invoice := &open[i]
		if _, err := r.SyncInvoice(invoice); err != nil {
			if errors.Is(err, ErrGatewayNotConfigured) {
				gateway := deref(invoice.Gateway)
				key := "billing:reconcile:gateway-not-configured:" + gateway
				if facades.Cache().Add(key, true, time.Hour) {
					facades.Log().Warning(fmt.Sprintf("billing run: payment gateway %s not configured (invoice %s)", gateway, invoice.Number))
				}
				continue
			}
			facades.Log().Warning(fmt.Sprintf("billing run: payment status of %s: %v", invoice.Number, err))
			continue
		}
		checked++
	}

	return checked
}
