package services

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// Payment events: every word from a gateway about an invoice (callbacks,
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
	PaymentOutcomeIgnored    = "ignored"
	PaymentOutcomeUnknown    = "unknown"
	PaymentOutcomeAmount     = "amount"
	PaymentOutcomeSignature  = "signature"
	PaymentOutcomeInvalid    = "invalid"
	PaymentOutcomeFailed     = "failed" // the gateway or the server failed
)

// ManualGateway is the gateway of an invoice an admin marked paid by hand.
const ManualGateway = "manual"

const (
	// paymentPayloadMax is enough of a gateway's answer to explain a
	// dispute, not a whole flood.
	paymentPayloadMax = 16 << 10
	// forgedPayloadMax: anyone can send a forged callback, keep less of it.
	forgedPayloadMax = 2 << 10
	// reconcileBatch is how many open payments one run asks about: each is
	// a gateway request.
	reconcileBatch = 20
)

// paymentRecord is a payment_events row being put together.
type paymentRecord struct {
	gateway, source, outcome     string
	invoiceID                    *uint
	reference, merchantRef       string
	status, message, ip, payload string
	totalAmount                  uint64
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
	row := models.PaymentEvent{
		Gateway: clip(r.gateway, 30), Source: r.source, InvoiceID: r.invoiceID,
		Reference: optional(clip(r.reference, 100)), MerchantRef: optional(clip(r.merchantRef, 60)),
		Status: optional(clip(r.status, 20)), TotalAmount: r.totalAmount, Outcome: r.outcome,
		Message: optional(clip(r.message, 255)), IP: optional(clip(r.ip, 45)), Payload: optional(r.payload),
	}
	if err := facades.Orm().Query().Create(&row); err != nil {
		facades.Log().Error("payment event not recorded: " + err.Error())
	}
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
	if _, err := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).
		Update("gateway_checked_at", carbon.NewDateTime(carbon.Now())); err != nil {
		return "", fmt.Errorf("note payment check: %w", err)
	}
	record := newPaymentRecord(gateway.Name(), PaymentSourceSync)
	record.invoiceID, record.reference = &invoice.ID, *invoice.GatewayReference
	event, raw, err := checker.Transaction(*invoice.GatewayReference)
	if err != nil {
		record.message = err.Error()
		record.save()
		return "", err
	}
	record.payload = clip(string(raw), paymentPayloadMax)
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
	outcome, err := r.markPaid(invoice, ManualGateway, &PaymentEvent{Reference: reference, TotalAmount: amount})
	if err != nil {
		return "", err
	}
	record := newPaymentRecord(ManualGateway, PaymentSourceAdmin)
	record.invoiceID, record.status, record.totalAmount = &invoice.ID, PaymentPaid, amount
	record.outcome, record.message = outcome, reason
	record.save()
	if outcome != PaymentOutcomePaid && outcome != PaymentOutcomeSuperseded {
		return "", ErrBillingInvoice
	}

	return outcome, nil
}

// VoidInvoice cancels an unpaid invoice (admin). A payment it opened stays
// open at the gateway; paying it still settles the invoice.
func (r *BillingService) VoidInvoice(invoice *models.Invoice) error {
	result, err := facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).
		Where("status", models.InvoiceUnpaid).Update("status", models.InvoiceCanceled)
	if err != nil {
		return fmt.Errorf("cancel invoice: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrBillingInvoice
	}

	return nil
}

// reconcile asks the gateway about open payments whose callback may have
// been lost: opened a while ago, not asked about lately, from the last week.
func (r *BillingService) reconcile() int {
	now := carbon.Now()
	var open []models.Invoice
	if err := facades.Orm().Query().WhereNotNull("gateway_reference").Where("gateway_status", PaymentPending).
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
		if _, err := r.SyncInvoice(&open[i]); err != nil {
			facades.Log().Warning(fmt.Sprintf("billing run: payment status of %s: %v", open[i].Number, err))
			continue
		}
		checked++
	}

	return checked
}
