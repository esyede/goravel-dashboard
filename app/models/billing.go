package models

import (
	"github.com/goravel/framework/support/carbon"
)

// Billing periods.
const (
	PeriodMonthly = "monthly"
	PeriodYearly  = "yearly"
	PeriodTrial   = "trial"
)

// Invoice statuses and kinds.
const (
	InvoiceUnpaid   = "unpaid"
	InvoicePaid     = "paid"
	InvoiceExpired  = "expired"
	InvoiceCanceled = "canceled"

	InvoiceNew     = "new"
	InvoiceRenewal = "renewal"
)

// Plan is something a team can subscribe to (see the billing migration).
type Plan struct {
	ID           uint `gorm:"primaryKey"`
	Code         string
	Name         string
	Description  *string
	PriceMonthly uint64
	PriceYearly  uint64
	Entitlements *string // JSON {"limits":{key:n},"allows":{key:bool}}
	SortOrder    int
	IsActive     bool
	IsDefault    bool
	CreatedAt    *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt    *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Plan) TableName() string {
	return "plans"
}

// Price is the plan's price for a period (0 = not sold for it).
func (p Plan) Price(period string) uint64 {
	if period == PeriodYearly {
		return p.PriceYearly
	}

	return p.PriceMonthly
}

// Subscription is a team's current plan and period (one row per team).
type Subscription struct {
	ID                uint `gorm:"primaryKey"`
	TeamID            uint
	PlanID            uint
	Period            string
	StartsAt          *carbon.DateTime
	EndsAt            *carbon.DateTime
	CancelAtPeriodEnd bool
	NextPlanID        *uint
	NextPeriod        *string
	CanceledAt        *carbon.DateTime
	TrialUsedAt       *carbon.DateTime
	ReminderStage     int
	EndedNotifiedAt   *carbon.DateTime
	CreatedAt         *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt         *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Subscription) TableName() string {
	return "subscriptions"
}

// Invoice is one bill of a team, with its current gateway payment.
type Invoice struct {
	ID                    uint `gorm:"primaryKey"`
	Number                string
	TeamID                *uint   // nil once the team is deleted; the invoice stays as the record
	TeamName              *string // the team's name when billed
	PlanID                uint
	PlanName              string
	Period                string
	Kind                  string
	Status                string
	Amount                uint64
	DueAt                 *carbon.DateTime
	PaidAt                *carbon.DateTime
	CreatedBy             *uint
	Attempts              int
	PendingPaymentGateway *string
	PendingPaymentChannel *string
	Gateway               *string // payment gateway name (tripay, …)
	GatewayReference      *string
	GatewayMerchantRef    *string
	GatewayStatus         *string
	PaymentMethod         *string
	PaymentName           *string
	PayCode               *string
	CheckoutURL           *string `gorm:"column:checkout_url"`
	QrURL                 *string `gorm:"column:qr_url"`
	FeeCustomer           uint64
	TotalAmount           uint64
	Instructions          *string
	TransactionExpiresAt  *carbon.DateTime
	GatewayCheckedAt      *carbon.DateTime // when the heartbeat last asked the gateway
	CreatedAt             *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt             *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Invoice) TableName() string {
	return "invoices"
}

// PaymentEvent is what a gateway said about a payment and what billing made
// of it (services.PaymentOutcome*).
type PaymentEvent struct {
	ID          uint `gorm:"primaryKey"`
	Gateway     string
	Source      string // callback, sync, checkout or admin
	InvoiceID   *uint
	Reference   *string
	MerchantRef *string
	Status      *string // the gateway's status (PAID, UNPAID, …)
	TotalAmount uint64
	Outcome     string
	Message     *string
	IP          *string          `gorm:"column:ip"`
	Payload     *string          // the raw body, cut to a size worth keeping
	CreatedAt   *carbon.DateTime `gorm:"autoCreateTime"`
}

func (PaymentEvent) TableName() string {
	return "payment_events"
}

// PaymentChannel is a way to pay, routed to one gateway (see the
// payment_channels migration).
type PaymentChannel struct {
	ID          uint `gorm:"primaryKey"`
	Code        string
	Name        string
	Description *string
	GroupName   string
	Gateway     string
	GatewayCode string
	FeeFlat     uint64
	FeePercent  string
	FeeMin      uint64
	FeeMax      uint64
	MinAmount   uint64
	MaxAmount   uint64
	ExpiryMin   int     // minutes; 0 = gateway default
	ExpiryMax   int     // minutes; 0 = gateway default
	Icon        *string // https URL or data: URL
	SortOrder   int
	IsActive    bool
	CreatedAt   *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt   *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (PaymentChannel) TableName() string {
	return "payment_channels"
}

type BillingMail struct {
	ID          uint `gorm:"primaryKey"`
	InvoiceID   uint
	Recipient   string
	Locale      string
	Data        JSON
	AvailableAt int64
}

func (BillingMail) TableName() string { return "billing_mail_outbox" }

type PaymentAttempt struct {
	ID          uint `gorm:"primaryKey"`
	InvoiceID   uint
	MerchantRef string
	Attempt     int
	Gateway     string
	Reference   *string
}
