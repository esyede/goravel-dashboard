package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	nethttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/facades"
)

// TriPay adapter (PaymentGateway "tripay", D25), after
// https://tripay.co.id/developer (closed payment):
// API calls carry "Authorization: Bearer <api key>"; a transaction is signed
// with HMAC-SHA256(merchant code + merchant ref + amount, private key); a
// callback is signed with HMAC-SHA256(raw JSON body, private key) in the
// X-Callback-Signature header.

func init() {
	RegisterPaymentGateway(NewTripay())
}

// TripayChannel is one payment channel of the merchant.
type TripayChannel struct {
	Group         string `json:"group"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	IconURL       string `json:"icon_url"`
	Active        bool   `json:"active"`
	MinimumAmount int64  `json:"minimum_amount"`
	MaximumAmount int64  `json:"maximum_amount"`
	FeeCustomer   struct {
		Flat    int64       `json:"flat"`
		Percent json.Number `json:"percent"`
	} `json:"fee_customer"`
}

// TripayTransaction is TriPay's answer to a create.
type TripayTransaction struct {
	Reference    string               `json:"reference"`
	MerchantRef  string               `json:"merchant_ref"`
	Method       string               `json:"payment_method"`
	MethodName   string               `json:"payment_name"`
	Amount       uint64               `json:"amount"`
	FeeCustomer  uint64               `json:"fee_customer"`
	PayCode      string               `json:"pay_code"`
	CheckoutURL  string               `json:"checkout_url"`
	QrURL        string               `json:"qr_url"`
	Status       string               `json:"status"`
	ExpiredTime  int64                `json:"expired_time"`
	Instructions []PaymentInstruction `json:"instructions"`
}

// TripayDetail is TriPay's answer about one transaction. Amount is the order
// items' total: the customer's fee comes on top.
type TripayDetail struct {
	Reference   string  `json:"reference"`
	MerchantRef *string `json:"merchant_ref"`
	Amount      uint64  `json:"amount"`
	FeeCustomer uint64  `json:"fee_customer"`
	Status      string  `json:"status"`
	PaidAt      *int64  `json:"paid_at"`
	OrderItems  []struct {
		Subtotal uint64 `json:"subtotal"`
	} `json:"order_items"`
}

// PaidTotal is what the customer paid. The docs leave open whether amount
// holds the customer's fee; the order items (the invoice amount alone)
// tell.
func (d *TripayDetail) PaidTotal() uint64 {
	var items uint64
	for _, item := range d.OrderItems {
		items += item.Subtotal
	}
	if d.FeeCustomer > 0 && (items == 0 || d.Amount == items) {
		return d.Amount + d.FeeCustomer
	}

	return d.Amount
}

// TripayCallback is the body TriPay posts on a status change.
type TripayCallback struct {
	Reference       string  `json:"reference"`
	MerchantRef     *string `json:"merchant_ref"`
	MethodCode      string  `json:"payment_method_code"`
	TotalAmount     uint64  `json:"total_amount"`
	FeeCustomer     uint64  `json:"fee_customer"`
	AmountReceived  uint64  `json:"amount_received"`
	IsClosedPayment int     `json:"is_closed_payment"`
	Status          string  `json:"status"` // PAID | FAILED | EXPIRED | REFUND
	PaidAt          *int64  `json:"paid_at"`
}

// Tripay talks to the TriPay API with the configured credentials.
type Tripay struct {
	http *nethttp.Client
}

func NewTripay() *Tripay {
	// Below http.request_timeout (10s): the request fails cleanly with a
	// gateway error instead of timing out while the call is still running.
	return &Tripay{http: &nethttp.Client{Timeout: 8 * time.Second}}
}

// tripayConfig reads a credential saved on Settings › Features › Billing
// (secrets decrypted). base_url stays config-only (tests, proxies).
func tripayConfig(key string) string {
	if key == "base_url" {
		return facades.Config().GetString("billing.tripay.base_url")
	}

	return NewSettingsService().String(nil, "tripay."+key)
}

func (r *Tripay) Name() string  { return "tripay" }
func (r *Tripay) Label() string { return "TriPay" }

// Mode is sandbox or production (TRIPAY_MODE).
func (r *Tripay) Mode() string {
	if tripayConfig("mode") == "production" {
		return "production"
	}

	return "sandbox"
}

// Configured reports whether every credential is set.
func (r *Tripay) Configured() bool {
	return tripayConfig("merchant_code") != "" && tripayConfig("api_key") != "" && tripayConfig("private_key") != ""
}

func (r *Tripay) baseURL() string {
	if base := tripayConfig("base_url"); base != "" {
		return strings.TrimSuffix(base, "/")
	}
	if tripayConfig("mode") == "production" {
		return "https://tripay.co.id/api"
	}

	return "https://tripay.co.id/api-sandbox"
}

// Channels lists the merchant's active channels (cached 10 minutes).
func (r *Tripay) Channels() ([]GatewayChannel, error) {
	if !r.Configured() {
		return nil, ErrGatewayNotConfigured
	}
	var channels []TripayChannel
	err := rememberJSON("billing.tripay.channels", 10*time.Minute, func() (any, error) {
		var fresh []TripayChannel
		err := r.call(nethttp.MethodGet, "/merchant/payment-channel", nil, &fresh)
		return fresh, err
	}, &channels)
	if err != nil {
		return nil, err
	}

	out := make([]GatewayChannel, 0, len(channels))
	for _, channel := range channels {
		if !channel.Active {
			continue
		}
		out = append(out, GatewayChannel{
			Gateway: r.Name(), Code: channel.Code, Name: channel.Name, Group: channel.Group, Icon: channel.IconURL,
			FeeFlat: uint64(max(channel.FeeCustomer.Flat, 0)), FeePercent: channel.FeeCustomer.Percent.String(),
			MinAmount: uint64(max(channel.MinimumAmount, 0)), MaxAmount: uint64(max(channel.MaximumAmount, 0)),
		})
	}

	return out, nil
}

// CreatePayment opens a closed payment (one order line: the plan).
// Settings are TriPay's admin fields (GatewaySettings): Merchant › API &
// Integration in the TriPay dashboard.
func (r *Tripay) Settings() []SettingField {
	return []SettingField{
		{Key: "tripay.mode", Kind: KindSelect, Default: "sandbox", Options: []string{"sandbox", "production"}},
		{Key: "tripay.merchant_code", Kind: KindString},
		{Key: "tripay.api_key", Kind: KindSecret},
		{Key: "tripay.private_key", Kind: KindSecret},
	}
}

// Test asks TriPay for the merchant's channels with the saved credentials,
// uncached (GatewayTester; the API key is what this call checks).
func (r *Tripay) Test() error {
	if !r.Configured() {
		return ErrGatewayNotConfigured
	}
	var channels []TripayChannel

	return r.call(nethttp.MethodGet, "/merchant/payment-channel", nil, &channels)
}

func (r *Tripay) CreatePayment(request PaymentRequest) (*Payment, error) {
	if !r.Configured() {
		return nil, ErrGatewayNotConfigured
	}
	amount := strconv.FormatUint(request.Amount, 10)
	form := url.Values{
		"method":         {request.Channel},
		"merchant_ref":   {request.MerchantRef},
		"amount":         {amount},
		"customer_name":  {request.CustomerName},
		"customer_email": {request.CustomerEmail},
		"callback_url":   {request.CallbackURL},
		"return_url":     {request.ReturnURL},
		"signature":      {r.sign(tripayConfig("merchant_code") + request.MerchantRef + amount)},
	}
	if request.ExpiresIn > 0 {
		form.Set("expired_time", strconv.FormatInt(time.Now().Add(time.Duration(request.ExpiresIn)*time.Minute).Unix(), 10))
	}
	form.Set("order_items[0][sku]", request.ItemSKU)
	form.Set("order_items[0][name]", request.ItemName)
	form.Set("order_items[0][price]", amount)
	form.Set("order_items[0][quantity]", "1")

	var transaction TripayTransaction
	if err := r.call(nethttp.MethodPost, "/transaction/create", form, &transaction); err != nil {
		return nil, err
	}

	return &Payment{
		Reference: transaction.Reference, MethodName: transaction.MethodName, FeeCustomer: transaction.FeeCustomer,
		PayCode: transaction.PayCode, CheckoutURL: transaction.CheckoutURL, QrURL: transaction.QrURL,
		Status: strings.ToUpper(transaction.Status), ExpiresAt: transaction.ExpiredTime, Instructions: transaction.Instructions,
	}, nil
}

// PaymentByMerchantRef recovers an attempt when create may have succeeded.
func (r *Tripay) PaymentByMerchantRef(merchantRef string) (*Payment, error) {
	var rows []struct {
		Reference   string          `json:"reference"`
		MerchantRef string          `json:"merchant_ref"`
		Status      string          `json:"status"`
		FeeCustomer *uint64         `json:"fee_customer"`
		PayCode     json.RawMessage `json:"pay_code"`
		CheckoutURL string          `json:"checkout_url"`
		QrURL       string          `json:"qr_url"`
		ExpiredAt   int64           `json:"expired_at"`
	}
	path := "/merchant/transactions?" + url.Values{"merchant_ref": {merchantRef}}.Encode()
	if err := r.call(nethttp.MethodGet, path, nil, &rows); err != nil {
		return nil, err
	}
	var payment *Payment
	for _, row := range rows {
		if row.MerchantRef != merchantRef {
			continue
		}
		if payment != nil || row.Reference == "" || row.Status == "" || row.FeeCustomer == nil {
			return nil, ErrGatewayRequest
		}
		var code string
		if err := json.Unmarshal(row.PayCode, &code); err != nil && len(row.PayCode) > 0 {
			var number json.Number
			if json.Unmarshal(row.PayCode, &number) == nil {
				code = number.String()
			}
		}
		payment = &Payment{Reference: row.Reference, Status: strings.ToUpper(row.Status), FeeCustomer: *row.FeeCustomer,
			PayCode: code, CheckoutURL: row.CheckoutURL, QrURL: row.QrURL, ExpiresAt: row.ExpiredAt}
	}
	return payment, nil
}

// Transaction asks TriPay where a payment stands.
func (r *Tripay) Transaction(reference string) (*PaymentEvent, []byte, error) {
	if !r.Configured() {
		return nil, nil, ErrGatewayNotConfigured
	}
	var raw json.RawMessage
	if err := r.call(nethttp.MethodGet, "/transaction/detail?"+url.Values{"reference": {reference}}.Encode(), nil, &raw); err != nil {
		return nil, nil, err
	}
	var detail TripayDetail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrGatewayRequest, err)
	}
	event := &PaymentEvent{
		Reference: detail.Reference, Status: strings.ToUpper(detail.Status),
		TotalAmount: detail.PaidTotal(), FeeCustomer: detail.FeeCustomer,
	}
	if detail.MerchantRef != nil {
		event.MerchantRef = *detail.MerchantRef
	}
	if detail.PaidAt != nil {
		event.PaidAt = *detail.PaidAt
	}

	return event, raw, nil
}

// ParseCallback verifies X-Callback-Signature over the raw body; only the
// "payment_status" event is documented (anything else is acknowledged).
func (r *Tripay) ParseCallback(body []byte, header func(string) string) (*PaymentEvent, error) {
	if !r.verify(body, header("X-Callback-Signature")) {
		return nil, ErrGatewaySignature
	}
	if header("X-Callback-Event") != "payment_status" {
		return nil, nil
	}
	var callback TripayCallback
	if err := json.Unmarshal(body, &callback); err != nil {
		return nil, fmt.Errorf("decode tripay callback: %w", err)
	}
	event := &PaymentEvent{
		Reference: callback.Reference, Status: strings.ToUpper(callback.Status),
		TotalAmount: callback.TotalAmount, FeeCustomer: callback.FeeCustomer,
	}
	if callback.MerchantRef != nil {
		event.MerchantRef = *callback.MerchantRef
	}
	if callback.PaidAt != nil {
		event.PaidAt = *callback.PaidAt
	}

	return event, nil
}

// verify checks a callback signature (constant time).
func (r *Tripay) verify(body []byte, signature string) bool {
	key := tripayConfig("private_key")
	if key == "" || signature == "" {
		return false
	}

	return hmac.Equal([]byte(r.sign(string(body))), []byte(strings.ToLower(strings.TrimSpace(signature))))
}

func (r *Tripay) sign(data string) string {
	mac := hmac.New(sha256.New, []byte(tripayConfig("private_key")))
	mac.Write([]byte(data))

	return hex.EncodeToString(mac.Sum(nil))
}

// call sends a request and decodes the {"success","message","data"} envelope.
func (r *Tripay) call(method, path string, form url.Values, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request, err := nethttp.NewRequest(method, r.baseURL()+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+tripayConfig("api_key"))
	request.Header.Set("Accept", "application/json")
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	response, err := r.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrGatewayRequest, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrGatewayRequest, err)
	}

	var envelope struct {
		Success *bool           `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("%w: status %d, unreadable answer", ErrGatewayRequest, response.StatusCode)
	}
	// Only a clear "no" is a refusal: after any other answer the payment may
	// exist, so the invoice keeps its claim.
	if envelope.Success == nil {
		return fmt.Errorf("%w: status %d, unclear answer", ErrGatewayRequest, response.StatusCode)
	}
	if !*envelope.Success {
		switch response.StatusCode {
		case 400, 401, 403, 422:
			return ErrGatewayRejected
		}
		return fmt.Errorf("%w: %s", ErrGatewayRequest, envelope.Message)
	}

	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("%w: %v", ErrGatewayRequest, err)
	}

	return nil
}
