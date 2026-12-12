package services

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Payment events: every word from a gateway about an invoice (callbacks,
// payments opened at checkout) is kept in payment_events with what billing
// made of it, so a disputed payment can be traced after the logs rotate.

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

const (
	// paymentPayloadMax is enough of a gateway's answer to explain a
	// dispute, not a whole flood.
	paymentPayloadMax = 16 << 10
	// forgedPayloadMax: anyone can send a forged callback, keep less of it.
	forgedPayloadMax = 2 << 10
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
