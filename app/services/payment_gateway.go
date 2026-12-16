package services

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"goravel/app/support"
)

// Payment gateways (D25): billing never talks to a provider directly. Each
// gateway (TriPay today; Midtrans, Xendit, … as one adapter file each)
// implements PaymentGateway and registers itself at boot. Every gateway
// whose credentials are set can take payments. Members pay with
// admin-managed payment channels (billing_channels.go), each routed to one
// gateway, so a channel can move to another provider or be switched off;
// each invoice remembers the gateway it was paid with.
// A gateway's callback arrives at /api/webhooks/{name}.

var (
	ErrGatewayNotConfigured = errors.New("billing.gateway_not_configured")
	ErrGatewayRequest       = errors.New("billing.gateway_failed")
	ErrGatewayRejected      = fmt.Errorf("%w: gateway declined the request", ErrGatewayRequest)
	ErrGatewaySignature     = errors.New("billing.gateway_signature")
)

// Payment event statuses (normalized from each provider's own words).
const (
	PaymentPaid    = "PAID"
	PaymentPending = "UNPAID"
	PaymentExpired = "EXPIRED"
	PaymentFailed  = "FAILED"
	PaymentRefund  = "REFUND"
)

// GatewayChannel is a channel as the gateway reports it (used to import
// payment channels; members pay with the admin-managed PaymentChannel rows).
type GatewayChannel struct {
	Gateway    string
	Code       string // the gateway's code
	Name       string
	Group      string
	Icon       string
	FeeFlat    uint64 // customer fee, IDR
	FeePercent string // customer fee, percent ("0.70")
	MinAmount  uint64 // 0 = no limit
	MaxAmount  uint64 // 0 = no limit
}

// PaymentRequest opens a payment for an invoice.
type PaymentRequest struct {
	Channel       string // the gateway's channel code
	MerchantRef   string // ours: "<invoice number>-<attempt>"
	Amount        uint64
	CustomerName  string
	CustomerEmail string
	ItemSKU       string
	ItemName      string
	CallbackURL   string
	ReturnURL     string
	ExpiresIn     int // minutes the payment stays open (0 = the gateway's default)
}

// PaymentInstruction is one block of payment steps (plain text or simple
// markup; the page renders it as text).
type PaymentInstruction struct {
	Title string   `json:"title"`
	Steps []string `json:"steps"`
}

// Payment is an opened payment.
type Payment struct {
	Reference    string
	MethodName   string
	FeeCustomer  uint64
	PayCode      string
	CheckoutURL  string
	QrURL        string
	Status       string // a Payment* status
	ExpiresAt    int64  // unix seconds, 0 = unknown
	Instructions []PaymentInstruction
}

// PaymentEvent is a verified callback.
type PaymentEvent struct {
	Reference   string
	MerchantRef string
	Status      string // a Payment* status
	TotalAmount uint64 // what the customer paid
	FeeCustomer uint64 // part of TotalAmount that is the gateway's fee
	PaidAt      int64  // unix seconds, 0 = now
}

// PaymentGateway is one provider.
type PaymentGateway interface {
	// Name is the URL-safe key (invoices, /api/webhooks/{name}).
	Name() string
	// Label is shown to admins ("TriPay").
	Label() string
	// Configured reports whether its credentials are set.
	Configured() bool
	// Mode is "sandbox" or "production" (shown to admins).
	Mode() string
	// Channels lists the gateway's channels (to import payment channels).
	Channels() ([]GatewayChannel, error)
	CreatePayment(request PaymentRequest) (*Payment, error)
	// ParseCallback verifies a callback (ErrGatewaySignature when it is not
	// authentic) and returns its event; nil means "acknowledge, nothing to
	// do" (another event type).
	ParseCallback(body []byte, header func(string) string) (*PaymentEvent, error)
}

// GatewaySettings is implemented by a gateway configured from the admin
// panel: its fields (credentials, mode, …) show in its own modal under
// Settings › Features › Billing, stored like every setting (secrets
// encrypted; an environment variable named in Env wins). Lang keys
// ui.settings_fields.<key with _ for .>.label/.help, or Label/Help.
type gatewayPaymentRecovery interface {
	PaymentByMerchantRef(string) (*Payment, error)
}

type GatewaySettings interface {
	Settings() []SettingField
}

// GatewayStatusChecker is implemented by a gateway that can say where a
// payment stands (a lost callback is caught by asking): the payment as an
// event, and the gateway's raw answer to keep.
type GatewayStatusChecker interface {
	Transaction(reference string) (*PaymentEvent, []byte, error)
}

// GatewayTester is implemented by a gateway that can check its saved
// credentials ("Test connection").
type GatewayTester interface {
	Test() error
}

// GatewaySettingFields returns a gateway's admin fields (none when it is
// configured some other way).
func GatewaySettingFields(gateway PaymentGateway) []SettingField {
	if configurable, ok := gateway.(GatewaySettings); ok {
		return configurable.Settings()
	}

	return nil
}

var (
	gatewaysMu sync.RWMutex
	gateways   = map[string]PaymentGateway{}
)

// RegisterPaymentGateway adds (or replaces) a gateway, at boot.
func RegisterPaymentGateway(gateway PaymentGateway) {
	gatewaysMu.Lock()
	defer gatewaysMu.Unlock()
	gateways[gateway.Name()] = gateway
	registerSettingFields("gateway:"+gateway.Name(), GatewaySettingFields(gateway))
}

// UnregisterPaymentGateway removes a gateway (tests).
func UnregisterPaymentGateway(name string) {
	gatewaysMu.Lock()
	defer gatewaysMu.Unlock()
	delete(gateways, name)
}

// PaymentGateways lists every registered gateway, by name.
func PaymentGateways() []PaymentGateway {
	gatewaysMu.RLock()
	defer gatewaysMu.RUnlock()
	out := make([]PaymentGateway, 0, len(gateways))
	for _, gateway := range gateways {
		out = append(out, gateway)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })

	return out
}

// FindPaymentGateway returns a registered gateway by name.
func FindPaymentGateway(name string) (PaymentGateway, bool) {
	gatewaysMu.RLock()
	defer gatewaysMu.RUnlock()
	gateway, ok := gateways[name]

	return gateway, ok
}

// ConfiguredGateways are the gateways members can pay with.
func ConfiguredGateways() []PaymentGateway {
	var out []PaymentGateway
	for _, gateway := range PaymentGateways() {
		if gateway.Configured() {
			out = append(out, gateway)
		}
	}

	return out
}

// GatewayCallbackPath is where a gateway posts status changes (under /api/:
// no session, so no CSRF; the gateway's signature authenticates it).
func GatewayCallbackPath(name string) string {
	return "/api/webhooks/" + name
}

// GatewayCallbackURL is the absolute callback URL to register with the
// provider.
func GatewayCallbackURL(name string) string {
	return support.Link(GatewayCallbackPath(name), "")
}
