package feature

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/goravel/framework/contracts/database/orm"
	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

const (
	tripayMerchant = "T0001"
	tripayKey      = "api-key"
	tripayPrivate  = "private-key"
)

// fakeTripay is TriPay's API for the tests: it checks the bearer key and
// the transaction signature exactly as documented.
type fakeTripay struct {
	*httptest.Server
	mu              sync.Mutex
	created         []map[string]string
	loseCreateReply bool
	refCount        int
	// detailStatus is what /transaction/detail reports ("" = UNPAID).
	detailStatus string
}

func newFakeTripay() *fakeTripay {
	f := &fakeTripay{}
	f.Server = httptest.NewServer(http.HandlerFunc(f.handle))

	return f
}

func (f *fakeTripay) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer "+tripayKey {
		_, _ = w.Write([]byte(`{"success":false,"message":"Invalid API Key"}`))
		return
	}
	switch r.URL.Path {
	case "/merchant/payment-channel":
		_, _ = w.Write([]byte(`{"success":true,"message":"Success","data":[
			{"group":"Virtual Account","code":"BRIVA","name":"BRI Virtual Account","icon_url":"","active":true,"minimum_amount":10000,"maximum_amount":10000000,"fee_customer":{"flat":0,"percent":0}},
			{"group":"E-Wallet","code":"QRIS","name":"QRIS","icon_url":"","active":true,"minimum_amount":1000,"maximum_amount":50000,"fee_customer":{"flat":750,"percent":"0.70"}}]}`))
	case "/transaction/create":
		_ = r.ParseForm()
		form := map[string]string{}
		for key := range r.PostForm {
			form[key] = r.PostForm.Get(key)
		}
		if form["signature"] != sign(tripayMerchant+form["merchant_ref"]+form["amount"]) {
			_, _ = w.Write([]byte(`{"success":false,"message":"Invalid signature"}`))
			return
		}
		f.mu.Lock()
		f.created = append(f.created, form)
		f.refCount++
		ref := fmt.Sprintf("T0001REF%04d", f.refCount)
		lost := f.loseCreateReply
		f.loseCreateReply = false
		f.mu.Unlock()
		if lost {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "message": "", "data": map[string]any{
			"reference": ref, "merchant_ref": form["merchant_ref"], "payment_method": form["method"], "payment_name": "BRI Virtual Account",
			"amount": json.Number(form["amount"]), "fee_customer": 0, "pay_code": "57585748548596587", "checkout_url": "https://tripay.co.id/checkout/" + ref,
			"status": "UNPAID", "expired_time": carbon.Now().AddDay().Timestamp(),
			"instructions": []map[string]any{{"title": "Internet Banking", "steps": []string{"Login", "Pay <b>57585748548596587</b>"}}},
		}})
	case "/merchant/transactions":
		f.mu.Lock()
		rows := []map[string]any{}
		for i, form := range f.created {
			if form["merchant_ref"] == r.URL.Query().Get("merchant_ref") {
				rows = append(rows, map[string]any{"reference": fmt.Sprintf("T0001REF%04d", i+1),
					"merchant_ref": form["merchant_ref"], "status": "UNPAID", "fee_customer": 0, "pay_code": "57585748548596587"})
			}
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": rows})
	case "/transaction/detail":
		f.mu.Lock()
		status := f.detailStatus
		f.mu.Unlock()
		if status == "" {
			status = "UNPAID"
		}
		// amount is the order items' total; the customer's fee comes on top.
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "message": "", "data": map[string]any{
			"reference": r.URL.Query().Get("reference"), "merchant_ref": nil, "status": status,
			"amount": 99000, "fee_customer": 4250, "paid_at": carbon.Now().Timestamp(),
		}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func sign(data string) string {
	mac := hmac.New(sha256.New, []byte(tripayPrivate))
	mac.Write([]byte(data))

	return hex.EncodeToString(mac.Sum(nil))
}

type BillingTestSuite struct {
	tests.FeatureSuite
	tripay        *fakeTripay
	billing       *services.BillingService
	owner, member *models.User
	team          *models.Team
	ownerCookie   *http.Cookie
	memberCookie  *http.Cookie
	free, pro     *models.Plan
	lite          *models.Plan
}

func TestBillingTestSuite(t *testing.T) {
	suite.Run(t, new(BillingTestSuite))
}

func (s *BillingTestSuite) SetupSuite() {
	s.tripay = newFakeTripay()
	facades.Config().Add("billing.tripay.base_url", s.tripay.URL)
}

func (s *BillingTestSuite) TearDownSuite() {
	s.tripay.Close()
	facades.Config().Add("billing.tripay.base_url", "")
}

func (s *BillingTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.tripay.mu.Lock()
	s.tripay.created, s.tripay.detailStatus, s.tripay.refCount, s.tripay.loseCreateReply = nil, "", 0, false
	s.tripay.mu.Unlock()
	s.billing = services.NewBillingService()
	// TriPay credentials as saved on Settings › Features › Billing.
	s.Empty(services.NewSettingsService().Update(map[string]string{
		services.FeatureSettingKey(services.FeatureBilling): "true",
		"tripay.merchant_code":                              tripayMerchant, "tripay.api_key": tripayKey, "tripay.private_key": tripayPrivate,
	}))
	services.ForgetBillingCache()

	s.owner = s.User("Budi", "budi@example.com")
	s.member = s.User("Citra", "citra@example.com")
	var err error
	s.team, err = services.NewTeamService().CreateTeam(s.owner, "Acme")
	s.Require().Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: s.member.ID, Role: services.RoleAdmin}))
	s.ownerCookie = s.MemberLogin("budi@example.com")
	s.memberCookie = s.MemberLogin("citra@example.com")

	plans := services.NewPlanService()
	s.free = s.plan(plans, services.PlanInput{Code: "free", Name: "Free", Active: true, Default: true,
		Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 2}, Allows: map[string]bool{services.FeatureAPI: false}}})
	s.pro = s.plan(plans, services.PlanInput{Code: "pro", Name: "Pro", PriceMonthly: 99000, PriceYearly: 990000, SortOrder: 2, Active: true,
		Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 10}, Allows: map[string]bool{services.FeatureAPI: true}}})
	s.lite = s.plan(plans, services.PlanInput{Code: "lite", Name: "Lite", PriceMonthly: 49000, SortOrder: 1, Active: true,
		Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 5}}})

	channels := services.NewChannelService()
	for _, input := range []services.ChannelInput{
		{Code: "BRIVA", Name: "BRI Virtual Account", Group: "Virtual Account", Gateway: "tripay", GatewayCode: "BRIVA", FeeFlat: 4250, MinAmount: 10000, MaxAmount: 10000000, ExpiryMax: 1440, Active: true},
		{Code: "QRIS", Name: "QRIS", Group: "QRIS", Gateway: "tripay", GatewayCode: "QRIS", FeeFlat: 750, FeePercent: "0.70", MaxAmount: 50000, ExpiryMax: 60, SortOrder: 1, Active: true},
	} {
		_, err := channels.Create(input)
		s.Require().Nil(err)
	}
}

func (s *BillingTestSuite) TearDownTest() {
	carbon.ClearTestNow()
}

// Entitlements follow the plan: admin defaults while billing is off, the
// default plan without a subscription, the trial plan during the trial
// (once per team).
func (s *BillingTestSuite) TestEntitlementsFollowThePlan() {
	s.switchBilling(false)
	s.Equal(5, services.TeamLimit(s.team, services.LimitTeamInvites))
	s.True(services.TeamAllows(nil, s.team, services.FeatureAPI))

	s.switchBilling(true)
	s.Equal(2, services.TeamLimit(s.team, services.LimitTeamInvites))
	s.False(services.TeamAllows(nil, s.team, services.FeatureAPI))
	s.Get(s.ownerCookie, fmt.Sprintf("/teams/%d/settings/api", s.team.ID)).AssertStatus(http.StatusForbidden)

	s.PostForm(s.ownerCookie, s.url("/billing/trial"), fmt.Sprintf("plan=%d", s.pro.ID)).AssertFound()
	s.Equal(services.BillingTrialing, s.billing.Status(s.team).State)
	s.Equal(10, services.TeamLimit(s.team, services.LimitTeamInvites))
	s.True(services.TeamAllows(nil, s.team, services.FeatureAPI))
	s.Get(s.ownerCookie, fmt.Sprintf("/teams/%d/settings/api", s.team.ID)).AssertOk()

	// The trial ends: back to Free; a second trial is refused.
	carbon.SetTestNow(carbon.Now().AddDays(15))
	services.ForgetBillingCache()
	s.Equal(services.BillingFree, s.billing.Status(s.team).State)
	s.Equal(2, services.TeamLimit(s.team, services.LimitTeamInvites))
	s.ErrorIs(s.billing.StartTrial(s.owner, s.team, s.pro.ID), services.ErrBillingTrialUsed)
}

// The trial is the owner's: deleting the team and starting a new one does
// not grant another.
func (s *BillingTestSuite) TestTrialIsOncePerOwner() {
	s.Nil(s.billing.StartTrial(s.owner, s.team, s.pro.ID))
	teams := services.NewTeamService()
	s.Nil(teams.DeleteTeam(s.owner, s.team))

	fresh, err := teams.CreateTeam(s.owner, "Acme 2")
	s.Require().Nil(err)
	s.False(s.billing.Status(fresh).CanTrial())
	s.ErrorIs(s.billing.StartTrial(s.owner, fresh, s.pro.ID), services.ErrBillingTrialUsed)
}

// Two of the owner's teams share one trial: the second is refused and
// nothing is written for it.
func (s *BillingTestSuite) TestTrialIsOncePerOwnerAcrossTeams() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.teams_per_user": "3"}))
	other, err := services.NewTeamService().CreateTeam(s.owner, "Acme 2")
	s.Require().Nil(err)

	s.Nil(s.billing.StartTrial(s.owner, s.team, s.pro.ID))
	s.ErrorIs(s.billing.StartTrial(s.owner, other, s.pro.ID), services.ErrBillingTrialUsed)
	exists, err := facades.Orm().Query().Model(&models.Subscription{}).Where("team_id", other.ID).Exists()
	s.Nil(err)
	s.False(exists)
	s.Equal(services.BillingFree, s.billing.Status(other).State)
}

// A payment for an invoice cancelled by a later checkout is recorded, but
// once that later invoice is paid it does not switch the plan back.
func (s *BillingTestSuite) TestLateCallbackOfCancelledInvoiceKeepsNewerPlan() {
	first, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	second, err := s.billing.Checkout(s.owner, s.team, s.lite.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().NotEqual(first.ID, second.ID)

	body := s.callbackBody(second.Number+"-1", "T0001REF0002", "PAID", 49000)
	s.callback(body, sign(string(body))).AssertOk()
	body = s.callbackBody(first.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()

	var late models.Invoice
	s.Nil(facades.Orm().Query().Where("id", first.ID).FirstOrFail(&late))
	s.Equal(models.InvoicePaid, late.Status, "the money is recorded")
	services.ForgetBillingCache()
	status := s.billing.Status(s.team)
	s.Equal(services.BillingActive, status.State)
	s.Equal(s.lite.ID, status.Subscription.PlanID, "the newer paid plan stays")
}

// Grace covers a late renewal, not a plan the owner cancelled.
func (s *BillingTestSuite) TestNoGraceAfterCancellingRenewal() {
	s.Nil(s.billing.Grant(s.team, s.pro.ID, 30, nil))
	carbon.SetTestNow(carbon.Now().AddDays(31))
	services.ForgetBillingCache()
	s.Equal(services.BillingGrace, s.billing.Status(s.team).State, "late renewal: grace")
	carbon.ClearTestNow()

	s.Nil(s.billing.CancelRenewal(s.owner, s.team, true))
	carbon.SetTestNow(carbon.Now().AddDays(31))
	services.ForgetBillingCache()
	status := s.billing.Status(s.team)
	s.Equal(services.BillingFree, status.State, "cancelled: ends with the period")
	s.Nil(status.GraceEndsAt)
}

// Only the owner reaches billing.
func (s *BillingTestSuite) TestOwnerOnly() {
	s.Get(s.memberCookie, s.url("/billing")).AssertStatus(http.StatusForbidden)
	s.NotContains(sidebar(s.Content(s.Get(s.memberCookie, s.url("/dashboard")))), s.url("/billing"))
	s.Contains(sidebar(s.Content(s.Get(s.ownerCookie, s.url("/dashboard")))), s.url("/billing"))
	_, err := s.billing.Checkout(s.member, s.team, s.pro.ID, models.PeriodMonthly)
	s.ErrorIs(err, services.ErrBillingForbidden)
}

// Checkout → choose a channel → signed TriPay transaction → signed callback
// → plan active for a month; a repeated callback changes nothing.
func (s *BillingTestSuite) TestCheckoutPayAndCallback() {
	page := s.Content(s.Get(s.ownerCookie, s.url("/billing")))
	s.Contains(page, `data-billing-state="free"`)
	s.Contains(page, "Rp 99.000")

	s.PostForm(s.ownerCookie, s.url("/billing/checkout"), fmt.Sprintf("plan=%d&period=monthly", s.pro.ID)).AssertFound()
	invoice := s.lastInvoice()
	s.Equal(models.InvoiceUnpaid, invoice.Status)
	s.Equal(uint64(99000), invoice.Amount)
	s.Equal(models.InvoiceNew, invoice.Kind)

	choose := s.Content(s.Get(s.ownerCookie, s.invoiceURL(invoice)))
	s.Contains(choose, `data-channel="BRIVA"`)
	s.NotContains(choose, `data-channel="QRIS"`, "QRIS max 50.000 does not take 99.000")

	s.PostForm(s.ownerCookie, s.invoiceURL(invoice)+"/pay", "method=BRIVA").AssertFound()
	s.Require().Len(s.tripay.created, 1)
	sent := s.tripay.created[0]
	s.Equal("BRIVA", sent["method"])
	s.Equal("99000", sent["amount"])
	s.Equal(invoice.Number+"-1", sent["merchant_ref"])
	s.Equal("budi@example.com", sent["customer_email"])
	s.Equal("1", sent["order_items[0][quantity]"])
	s.NotEmpty(sent["expired_time"], "the channel's maximum expiry is sent")
	s.Regexp(`^https?://[^/]+/api/webhooks/tripay$`, sent["callback_url"], "TriPay needs an absolute callback URL")
	s.Regexp(`^https?://[^/]+/teams/\d+/billing/invoices/INV\d{8}[0-9A-F]{6}$`, sent["return_url"], "the URL carries the number, with no separators")

	pay := s.Content(s.Get(s.ownerCookie, s.invoiceURL(invoice)))
	s.Contains(pay, "57585748548596587")
	s.Contains(pay, "data-invoice-poll")

	body := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(body, "bad-signature").AssertStatus(http.StatusUnauthorized)
	res := s.callback(body, sign(string(body)))
	res.AssertOk()
	s.Contains(s.Content(res), `"success":true`)

	paid := s.lastInvoice()
	s.Equal(models.InvoicePaid, paid.Status)

	// The poll fetches only the status list, which now says paid.
	poll := s.Content(s.Get(s.ownerCookie, s.invoiceURL(invoice)+"?part=status"))
	s.True(strings.HasPrefix(poll, `<ul class="list-group no-margin" id="invoice-status">`))
	s.Contains(poll, `data-invoice-status="paid"`)
	s.NotContains(poll, "<html")
	s.Contains(pay, `?part=status`)

	status := s.billing.Status(s.team)
	s.Equal(services.BillingActive, status.State)
	s.Equal(s.pro.ID, status.Plan.ID)
	ends := status.Subscription.EndsAt.StdTime()
	s.InDelta(30, ends.Sub(carbon.Now().StdTime()).Hours()/24, 1.5)
	s.Equal(10, services.TeamLimit(s.team, services.LimitTeamInvites))

	count, _ := facades.Orm().Query().Model(&models.Notification{}).Where("type", "billing.paid").Count()
	s.Equal(int64(1), count)

	// TriPay retries: applied once.
	s.callback(body, sign(string(body))).AssertOk()
	s.Equal(ends, s.billing.Status(s.team).Subscription.EndsAt.StdTime())
	count, _ = facades.Orm().Query().Model(&models.Notification{}).Where("type", "billing.paid").Count()
	s.Equal(int64(1), count)
}

// A paid amount that does not match the invoice is refused.
func (s *BillingTestSuite) TestCallbackAmountMustMatch() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))

	body := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 1000)
	s.callback(body, sign(string(body))).AssertStatus(http.StatusUnprocessableEntity)
	s.Equal(models.InvoiceUnpaid, s.lastInvoice().Status)
	s.Equal(services.BillingFree, s.billing.Status(s.team).State)
}

// Near the end a renewal invoice is issued and reminders go out; unpaid,
// the plan works through the grace period, then the team is back on Free.
// Paying in grace continues from the old end.
func (s *BillingTestSuite) TestRenewalGraceAndEnd() {
	s.Nil(s.billing.Grant(s.team, s.pro.ID, 5, nil))

	result := s.billing.Run()
	s.Equal(1, result.Renewals)
	s.Equal(1, result.Reminders)
	renewal := s.lastInvoice()
	s.Equal(models.InvoiceRenewal, renewal.Kind)
	s.Equal(uint64(99000), renewal.Amount)
	s.Zero(s.billing.Run().Renewals, "issued once")

	end := s.billing.Status(s.team).Subscription.EndsAt.StdTime()
	carbon.SetTestNow(carbon.FromStdTime(end).AddDay())
	services.ForgetBillingCache()
	s.Equal(services.BillingGrace, s.billing.Status(s.team).State)
	s.Equal(10, services.TeamLimit(s.team, services.LimitTeamInvites), "grace keeps the plan")
	s.Zero(s.billing.Run().Ended)

	// Paid during grace: the new period starts at the old end.
	s.Require().Nil(s.billing.Pay(s.owner, s.team, renewal, "BRIVA"))
	body := s.callbackBody(renewal.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()
	status := s.billing.Status(s.team)
	s.Equal(services.BillingActive, status.State)
	s.Equal(carbon.FromStdTime(end).AddMonthNoOverflow().StdTime().Unix(), status.Subscription.EndsAt.StdTime().Unix())

	// Next time nobody pays: grace runs out, the plan ends.
	carbon.SetTestNow(carbon.FromStdTime(status.Subscription.EndsAt.StdTime()).AddDays(4))
	services.ForgetBillingCache()
	result = s.billing.Run()
	s.Equal(1, result.Ended)
	s.Equal(services.BillingFree, s.billing.Status(s.team).State)
	s.Equal(2, services.TeamLimit(s.team, services.LimitTeamInvites))
	count, _ := facades.Orm().Query().Model(&models.Notification{}).Where("type", "billing.ended").Count()
	s.Equal(int64(1), count)
}

// A cheaper plan is scheduled for the renewal, which then bills it.
func (s *BillingTestSuite) TestDowngradeAtRenewal() {
	s.Nil(s.billing.Grant(s.team, s.pro.ID, 20, nil))
	invoice, err := s.billing.Checkout(s.owner, s.team, s.lite.ID, models.PeriodMonthly)
	s.Nil(err)
	s.Nil(invoice, "nothing to pay now")
	s.Contains(s.Content(s.Get(s.ownerCookie, s.url("/billing"))), "Switches to Lite")

	carbon.SetTestNow(carbon.Now().AddDays(15))
	s.Equal(1, s.billing.Run().Renewals)
	renewal := s.lastInvoice()
	s.Equal(s.lite.ID, renewal.PlanID)
	s.Equal(uint64(49000), renewal.Amount)
}

// Admin: plan form validation, grant and end.
func (s *BillingTestSuite) TestAdminManagesPlansAndSubscriptions() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	s.Contains(s.Content(s.Get(admin, "/admin/billing/plans")), `data-plan="pro"`)
	bad := s.PostForm(admin, "/admin/billing/plans", "code=Bad+Code&name=&price_monthly=1000&is_default=true&is_active=true")
	bad.AssertStatus(http.StatusUnprocessableEntity)
	body := s.Content(bad)
	s.Contains(body, "Use 2–50 lowercase letters")
	s.Contains(body, "The default plan must be free")

	s.PostForm(admin, "/admin/billing/plans", "code=team&name=Team&price_monthly=150000&is_active=true&limit_team_invites=25&allow_api=yes").AssertFound()
	var created models.Plan
	s.Require().Nil(facades.Orm().Query().Where("code", "team").First(&created))
	s.Equal(uint64(150000), created.PriceMonthly)
	s.Contains(*created.Entitlements, `"team_invites":25`)

	res, err := s.Http(s.T()).WithCookie(admin).WithHeader("HX-Request", "true").Get(fmt.Sprintf("/admin/billing/plans/%d/edit", created.ID))
	s.Require().Nil(err)
	fragment := s.Content(res)
	s.Contains(fragment, `id="plan-form"`)
	s.NotContains(fragment, "<html", "the modal gets the form only")
	s.Contains(s.Content(s.Get(admin, "/admin/billing/plans/create")), `class="box modal-page"`)

	s.PostForm(admin, fmt.Sprintf("/admin/billing/teams/%d/grant", s.team.ID), fmt.Sprintf("plan=%d&days=30", created.ID)).AssertFound()
	s.Equal(25, services.TeamLimit(s.team, services.LimitTeamInvites))
	s.Contains(s.Content(s.Get(admin, "/admin/billing/subscriptions")), fmt.Sprintf(`data-subscription="%d"`, s.team.ID))

	s.PostForm(admin, fmt.Sprintf("/admin/billing/teams/%d/end", s.team.ID), "").AssertFound()
	s.Equal(services.BillingFree, s.billing.Status(s.team).State)
	s.Equal(2, services.TeamLimit(s.team, services.LimitTeamInvites))
}

// manualPay is a second gateway, registered only by this test: billing
// works with any adapter — channels are merged, the invoice records the
// gateway, and its callback lands at /api/webhooks/manualpay.
type manualPay struct{}

func (manualPay) Name() string     { return "manualpay" }
func (manualPay) Label() string    { return "Manual Pay" }
func (manualPay) Configured() bool { return true }
func (manualPay) Mode() string     { return "sandbox" }
func (manualPay) Channels() ([]services.GatewayChannel, error) {
	return []services.GatewayChannel{{Gateway: "manualpay", Code: "BANK", Name: "Manual bank transfer", Group: "Bank"}}, nil
}
func (manualPay) CreatePayment(request services.PaymentRequest) (*services.Payment, error) {
	return &services.Payment{Reference: "MP-" + request.MerchantRef, MethodName: "Manual bank transfer", PayCode: "1234567890", Status: services.PaymentPending}, nil
}
func (manualPay) ParseCallback(body []byte, header func(string) string) (*services.PaymentEvent, error) {
	if header("X-Manual-Token") != "secret" {
		return nil, services.ErrGatewaySignature
	}
	var event services.PaymentEvent
	err := json.Unmarshal(body, &event)

	return &event, err
}

func (s *BillingTestSuite) TestAnyGatewayPlugsIn() {
	services.RegisterPaymentGateway(manualPay{})
	defer services.UnregisterPaymentGateway("manualpay")

	_, err := services.NewChannelService().Create(services.ChannelInput{Code: "BANK", Name: "Manual bank transfer", Group: "Bank Transfer", Gateway: "manualpay", GatewayCode: "BANK", Active: true})
	s.Require().Nil(err)
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	choose := s.Content(s.Get(s.ownerCookie, s.invoiceURL(invoice)))
	s.Contains(choose, `data-channel="BRIVA"`)
	s.Contains(choose, `data-channel="BANK"`)

	s.PostForm(s.ownerCookie, s.invoiceURL(invoice)+"/pay", "method=BANK").AssertFound()
	paying := s.lastInvoice()
	s.Equal("manualpay", *paying.Gateway)
	s.Equal("MP-"+invoice.Number+"-1", *paying.GatewayReference)
	s.Empty(s.tripay.created, "TriPay is not involved")

	body, _ := json.Marshal(services.PaymentEvent{Reference: *paying.GatewayReference, MerchantRef: invoice.Number + "-1", Status: services.PaymentPaid, TotalAmount: 99000})
	post := func(token string) testinghttp.Response {
		res, err := s.Http(s.T()).WithHeaders(map[string]string{"Content-Type": "application/json", "X-Manual-Token": token}).
			Post(services.GatewayCallbackPath("manualpay"), bytes.NewReader(body))
		s.Require().Nil(err)
		return res
	}
	post("wrong").AssertStatus(http.StatusUnauthorized)
	post("secret").AssertOk()
	s.Equal(models.InvoicePaid, s.lastInvoice().Status)
	s.Equal(services.BillingActive, s.billing.Status(s.team).State)

	// An unknown gateway has no callback.
	res, err := s.Http(s.T()).WithHeader("Content-Type", "application/json").Post(services.GatewayCallbackPath("nope"), bytes.NewReader(body))
	s.Require().Nil(err)
	res.AssertNotFound()

	s.Admin("Root", "admin@saas.test")
	plans := s.Content(s.Get(s.AdminLogin("admin@saas.test"), "/admin/billing/plans"))
	s.Contains(plans, `data-gateway="manualpay"`)
	s.Contains(plans, `data-gateway="tripay"`)
	// Settings buttons open the shared settings modal instead of a page.
	s.Contains(plans, `id="feature-modal"`)
	s.Contains(plans, `hx-get="/admin/features/billing/settings"`)
	s.Contains(plans, `hx-get="/admin/features/billing/gateways/tripay"`)
}

// A channel can move to another provider (members keep paying "BRIVA")
// and can be switched off for maintenance.
func (s *BillingTestSuite) TestChannelsRerouteAndMaintenance() {
	services.RegisterPaymentGateway(manualPay{})
	defer services.UnregisterPaymentGateway("manualpay")
	channels := services.NewChannelService()
	briva, err := channels.FindByCode("BRIVA")
	s.Require().Nil(err)

	// Maintenance: off → hidden and refused.
	s.Nil(channels.SetActive(briva, false))
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.NotContains(s.Content(s.Get(s.ownerCookie, s.invoiceURL(invoice))), `data-channel="BRIVA"`)
	s.ErrorIs(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"), services.ErrBillingChannel)

	// Back on, routed to the other provider: same code, other gateway.
	s.Nil(channels.Update(briva, services.ChannelInput{Name: briva.Name, Group: briva.GroupName, Gateway: "manualpay", GatewayCode: "BRI-VA", MinAmount: 10000, Active: true}))
	s.Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))
	paying := s.lastInvoice()
	s.Equal("manualpay", *paying.Gateway)
	s.Equal("BRIVA", *paying.PaymentMethod)
	s.Empty(s.tripay.created, "TriPay no longer handles BRIVA")
}

// Deleting a channel never breaks an invoice: the invoice keeps its own
// copy (code, name, pay code, instructions, gateway), a payment opened
// before still arrives and is applied, and paid invoices keep their record.
func (s *BillingTestSuite) TestDeletingAChannelKeepsInvoices() {
	channels := services.NewChannelService()
	paid, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, paid, "BRIVA"))
	body := s.callbackBody(paid.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()

	pending, err := s.billing.Checkout(s.owner, s.team, s.lite.ID, models.PeriodMonthly)
	s.Require().Nil(err) // a cheaper plan while Pro is active: scheduled, no invoice
	s.Nil(pending)
	s.Nil(s.billing.End(s.team, nil))
	open, err := s.billing.Checkout(s.owner, s.team, s.lite.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, open, "QRIS"))

	for _, code := range []string{"BRIVA", "QRIS"} {
		row, err := channels.FindByCode(code)
		s.Require().Nil(err)
		s.Nil(channels.Delete(row))
	}

	// Both invoice pages still render from the invoice's own data.
	s.Contains(s.Content(s.Get(s.ownerCookie, s.invoiceURL(paid))), "BRI Virtual Account")
	page := s.Content(s.Get(s.ownerCookie, s.invoiceURL(open)))
	s.Contains(page, "57585748548596587")
	s.Contains(page, "data-invoice-poll")

	// The payment opened before the deletion is still recorded.
	body = s.callbackBody(open.Number+"-1", "T0001REF0002", "PAID", 49000)
	s.callback(body, sign(string(body))).AssertOk()
	s.Equal(models.InvoicePaid, s.lastInvoice().Status)
	s.Equal(s.lite.ID, s.billing.Status(s.team).Plan.ID)

	// Admin lists are unaffected.
	s.Admin("Root", "admin@saas.test")
	s.Contains(s.Content(s.Get(s.AdminLogin("admin@saas.test"), "/admin/billing/invoices")), paid.Number)
}

// Admin: list with filters, modal form (fragment over htmx), validation,
// icon upload, toggle and import.
func (s *BillingTestSuite) TestAdminManagesChannels() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	list := s.Content(s.Get(admin, "/admin/billing/channels"))
	s.Contains(list, `data-channel-row="BRIVA"`)
	s.Contains(list, "Rp 4.250")
	s.NotContains(s.Content(s.Get(admin, "/admin/billing/channels?status=inactive")), `data-channel-row="BRIVA"`)

	briva, _ := services.NewChannelService().FindByCode("BRIVA")
	res, err := s.Http(s.T()).WithCookie(admin).WithHeader("HX-Request", "true").Get(fmt.Sprintf("/admin/billing/channels/%d/edit", briva.ID))
	s.Require().Nil(err)
	fragment := s.Content(res)
	s.Contains(fragment, `id="channel-form"`)
	s.Contains(fragment, `<select id="group" name="group"`)
	s.Contains(fragment, `value="Virtual Account" selected`)
	s.Contains(fragment, `value="Crypto"`)
	s.NotContains(fragment, "<html", "the modal gets the form only")

	bad := s.multipartForm(admin, "POST", "/admin/billing/channels", map[string]string{
		"code": "bad code", "name": "", "group": "VA", "gateway": "tripay", "gateway_code": "X", "min_amount": "50000", "max_amount": "1000", "status": "active",
	}, nil)
	bad.AssertStatus(http.StatusUnprocessableEntity)
	body := s.Content(bad)
	s.Contains(body, "Use 2–40 capital letters")
	s.Contains(body, "Select a payment channel group.")
	s.Contains(body, "The minimum cannot be above the maximum.")

	s.multipartForm(admin, "POST", "/admin/billing/channels", map[string]string{
		"code": "bcava", "name": "BCA Virtual Account", "group": "Virtual Account", "gateway": "tripay", "gateway_code": "BCAVA",
		"fee_flat": "5.500", "fee_percent": "0,5", "expiry_max": "4320", "status": "active",
	}, pngBytes()).AssertFound()
	bca, err := services.NewChannelService().FindByCode("BCAVA")
	s.Require().Nil(err)
	s.Equal(uint64(5500), bca.FeeFlat)
	s.Equal("0.5", bca.FeePercent)
	s.Equal(4320, bca.ExpiryMax)
	s.Require().NotNil(bca.Icon)
	s.True(strings.HasPrefix(*bca.Icon, "data:image/png;base64,"))
	iconForm := s.Content(s.Get(admin, fmt.Sprintf("/admin/billing/channels/%d/edit", bca.ID)))
	s.Contains(iconForm, `class="channel-icon-preview"`)
	s.Contains(iconForm, *bca.Icon)

	toggled := s.PatchForm(admin, fmt.Sprintf("/admin/billing/channels/%d/toggle", bca.ID), "")
	toggled.AssertOk()
	s.Contains(s.Content(toggled), `data-channel-row="BCAVA"`)
	bca, _ = services.NewChannelService().FindByCode("BCAVA")
	s.False(bca.IsActive)

	// Import adds what is missing (the fake TriPay lists BRIVA and QRIS).
	_, err = facades.Orm().Query().Where("code", "QRIS").Delete(&models.PaymentChannel{})
	s.Nil(err)
	s.PostForm(admin, "/admin/billing/channels/import", "provider=tripay").AssertFound()
	qris, err := services.NewChannelService().FindByCode("QRIS")
	s.Require().Nil(err)
	s.Equal("tripay", qris.Gateway)
	s.Equal(uint64(750), qris.FeeFlat)
	s.Equal(uint64(50000), qris.MaxAmount)
	_, err = facades.Orm().Query().Exec("UPDATE payment_channels SET group_name = ? WHERE id = ?", "Unknown group", qris.ID)
	s.Error(err)
}

func (s *BillingTestSuite) multipartForm(cookie *http.Cookie, method, uri string, fields map[string]string, icon []byte) testinghttp.Response {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range fields {
		s.Nil(writer.WriteField(name, value))
	}
	if icon != nil {
		part, err := writer.CreateFormFile("icon", "icon.png")
		s.Nil(err)
		_, _ = part.Write(icon)
	}
	s.Nil(writer.Close())
	request := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", writer.FormDataContentType())
	var res testinghttp.Response
	var err error
	if method == "PATCH" {
		res, err = request.Patch(uri, &body)
	} else {
		res, err = request.Post(uri, &body)
	}
	s.Require().Nil(err)

	return res
}

// Billing off closes its pages, but TriPay's callback stays open so a late
// payment is still recorded.
func (s *BillingTestSuite) TestFeatureOffKeepsTheCallback() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))

	s.switchBilling(false)
	s.Get(s.ownerCookie, s.url("/billing")).AssertNotFound()
	body := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()
	s.Equal(models.InvoicePaid, s.lastInvoice().Status)
}

// A payment made during maintenance is still recorded: a callback refused
// then may never be retried.
func (s *BillingTestSuite) TestMaintenanceKeepsTheCallback() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))

	s.Empty(services.NewSettingsService().Update(map[string]string{"app.maintenance": "true"}))
	s.Get(s.ownerCookie, s.url("/billing")).AssertStatus(http.StatusServiceUnavailable)
	body := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()
	s.Equal(models.InvoicePaid, s.lastInvoice().Status)
}

// Each attempt opens a real gateway transaction, so an invoice allows only
// so many.
func (s *BillingTestSuite) TestPaymentAttemptsAreCapped() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	_, err = facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).Update("attempts", services.MaxPaymentAttempts)
	s.Require().Nil(err)

	s.PostForm(s.ownerCookie, s.invoiceURL(invoice)+"/pay", "method=BRIVA").AssertFound()
	s.Empty(s.tripay.created)
	s.ErrorIs(s.billing.Pay(s.owner, s.team, s.lastInvoice(), "BRIVA"), services.ErrBillingAttempts)
}

// Trials, checkouts and payments are capped per member and per team.
func (s *BillingTestSuite) TestCheckoutsAreThrottled() {
	for range 10 {
		s.PostForm(s.ownerCookie, s.url("/billing/checkout"), "plan=0&period=monthly").AssertFound()
	}
	s.PostForm(s.ownerCookie, s.url("/billing/checkout"), "plan=0&period=monthly").AssertStatus(http.StatusTooManyRequests)
}

// ---- helpers ----------------------------------------------------------------

func (s *BillingTestSuite) plan(plans *services.PlanService, input services.PlanInput) *models.Plan {
	plan, err := plans.Create(input)
	s.Require().Nil(err)

	return plan
}

func (s *BillingTestSuite) switchBilling(on bool) {
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureBilling): fmt.Sprint(on)}))
	services.ForgetBillingCache()
}

func (s *BillingTestSuite) url(path string) string {
	return fmt.Sprintf("/teams/%d%s", s.team.ID, path)
}

func (s *BillingTestSuite) invoiceURL(invoice *models.Invoice) string {
	return s.url("/billing/invoices/" + invoice.Number)
}

func (s *BillingTestSuite) lastInvoice() *models.Invoice {
	var invoice models.Invoice
	s.Require().Nil(facades.Orm().Query().Where("team_id", s.team.ID).OrderByDesc("id").First(&invoice))

	return &invoice
}

func (s *BillingTestSuite) callbackBody(merchantRef, reference, status string, total int) []byte {
	body, _ := json.Marshal(map[string]any{
		"reference": reference, "merchant_ref": merchantRef, "payment_method": "BRI Virtual Account", "payment_method_code": "BRIVA",
		"total_amount": total, "fee_merchant": 2000, "fee_customer": 0, "total_fee": 2000, "amount_received": total - 2000,
		"is_closed_payment": 1, "status": status, "paid_at": carbon.Now().Timestamp(), "note": nil,
	})

	return body
}

func (s *BillingTestSuite) callback(body []byte, signature string) testinghttp.Response {
	res, err := s.Http(s.T()).WithHeaders(map[string]string{
		"Content-Type": "application/json", "X-Callback-Signature": signature, "X-Callback-Event": "payment_status",
	}).Post(services.GatewayCallbackPath("tripay"), bytes.NewReader(body))
	s.Require().Nil(err)

	return res
}

// A late expiry or failure callback does not mask a payment.
func (s *BillingTestSuite) TestLateExpiryKeepsThePaidStatus() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	body := s.callbackBody(invoice.Number+"-1", "T0001LATE", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()
	body = s.callbackBody(invoice.Number+"-1", "T0001LATE", "EXPIRED", 99000)
	s.callback(body, sign(string(body))).AssertOk()

	var stored models.Invoice
	s.Nil(facades.Orm().Query().Where("id", invoice.ID).FirstOrFail(&stored))
	s.Equal(models.InvoicePaid, stored.Status)
	s.Equal("PAID", *stored.GatewayStatus)
}

// paymentEvents lists the invoice's payment events as "source:outcome".
func (s *BillingTestSuite) paymentEvents(invoice *models.Invoice) []string {
	var rows []models.PaymentEvent
	s.Require().Nil(facades.Orm().Query().Where("invoice_id", invoice.ID).OrderBy("id").Get(&rows))
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Source+":"+row.Outcome)
	}

	return out
}

// Payment outcomes are recorded without storing raw webhook bodies.
func (s *BillingTestSuite) TestPaymentEventsAreRecorded() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))

	s.callback([]byte(strings.Repeat("x", 10000)), "forged").AssertStatus(http.StatusUnauthorized)
	wrong := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 50000)
	s.callback(wrong, sign(string(wrong))).AssertStatus(http.StatusUnprocessableEntity)
	paid := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(paid, sign(string(paid))).AssertOk()
	s.callback(paid, sign(string(paid))).AssertOk()

	s.Equal([]string{"checkout:opened", "callback:amount", "callback:paid", "callback:repeated"}, s.paymentEvents(invoice))
	var forged models.PaymentEvent
	s.Require().Nil(facades.Orm().Query().Where("outcome", services.PaymentOutcomeSignature).FirstOrFail(&forged))
	s.Nil(forged.InvoiceID)
	s.NotNil(forged.IP)
	s.Nil(forged.Payload)
	var applied models.PaymentEvent
	s.Require().Nil(facades.Orm().Query().Where("outcome", services.PaymentOutcomePaid).FirstOrFail(&applied))
	s.Equal("T0001REF0001", *applied.Reference)
	s.Equal(uint64(99000), applied.TotalAmount)
}

// A payment whose callback never came is caught by asking TriPay.
func (s *BillingTestSuite) TestHeartbeatCatchesALostCallback() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))
	s.tripay.detailStatus = "PAID"

	s.Equal(0, s.billing.Run().Checked, "a payment opened moments ago is left to its callback")
	_, err = facades.Orm().Query().Exec("UPDATE invoices SET updated_at = ? WHERE id = ?", carbon.NewDateTime(carbon.Now().SubMinutes(20)), invoice.ID)
	s.Require().Nil(err)
	s.Equal(1, s.billing.Run().Checked)

	paid := s.lastInvoice()
	s.Equal(models.InvoicePaid, paid.Status)
	s.Equal(uint64(103250), paid.TotalAmount)
	s.Equal(services.BillingActive, s.billing.Status(s.team).State)
	s.Equal([]string{"checkout:opened", "sync:paid"}, s.paymentEvents(invoice))
	s.Equal(0, s.billing.Run().Checked)
}

// Admins follow an invoice's payments and settle it by hand.
func (s *BillingTestSuite) TestAdminFollowsAndSettlesAnInvoice() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))
	page := "/admin/billing/invoices/" + invoice.Number
	// Links made before invoice URLs carried the number still open it.
	s.Get(admin, fmt.Sprintf("/admin/billing/invoices/%d", invoice.ID)).AssertOk()
	s.Get(s.ownerCookie, s.url(fmt.Sprintf("/billing/invoices/%d", invoice.ID))).AssertOk()
	act := func(path, form string) string {
		s.PostForm(admin, path, form).AssertFound()
		return s.Content(s.Get(admin, page))
	}

	s.Contains(s.Content(s.Get(admin, "/admin/billing/invoices")), `href="`+page+`"`)
	body := s.Content(s.Get(admin, page))
	s.Contains(body, "T0001REF0001")
	s.Contains(body, `data-event="opened"`)
	s.Contains(body, "data-sync")
	s.Contains(body, "data-mark-paid")

	s.Contains(act(page+"/sync", ""), flashed("billing.admin.synced"))
	s.Equal([]string{"checkout:opened", "sync:pending"}, s.paymentEvents(invoice))

	s.Contains(act(page+"/payment", "reason=+"), flashed("billing.admin.reason_required"))
	s.Contains(act(page+"/payment", "reason=BCA+transfer+12%2F12"), flashed("billing.admin.marked_paid"))
	paid := s.lastInvoice()
	s.Equal(models.InvoicePaid, paid.Status)
	s.Equal(services.ManualGateway, *paid.Gateway)
	s.Equal(services.BillingActive, s.billing.Status(s.team).State)
	var manual models.PaymentEvent
	s.Require().Nil(facades.Orm().Query().Where("invoice_id", invoice.ID).Where("source", services.PaymentSourceAdmin).FirstOrFail(&manual))
	s.Equal(services.PaymentOutcomePaid, manual.Outcome)
	s.Equal("BCA transfer 12/12", *manual.Message)
	logged, _ := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "admin.invoice_marked_paid").Count()
	s.Equal(int64(1), logged)

	// The gateway payment left open is paid too: a duplicate to refund.
	late := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 99000)
	s.callback(late, sign(string(late))).AssertOk()
	events := s.paymentEvents(invoice)
	s.Equal("callback:duplicate", events[len(events)-1])
	s.Contains(act(page+"/payment", "reason=again"), flashed("billing.errors.invoice_closed"))

	renewal, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodYearly)
	s.Require().Nil(err)
	page = "/admin/billing/invoices/" + renewal.Number
	s.Contains(act(page+"/sync", ""), flashed("billing.errors.invoice_closed"))
	s.Contains(act(page+"/cancel", ""), flashed("billing.admin.voided"))
	s.Equal(models.InvoiceCanceled, s.lastInvoice().Status)
	s.Contains(act(page+"/cancel", ""), flashed("billing.errors.invoice_closed"))
}

// Each payment by hand gets its own reference: (gateway, reference) is a
// unique key, so a shared one would refuse every invoice after the first.
func (s *BillingTestSuite) TestAdminsMarkManyInvoicesPaidByHand() {
	for _, number := range []string{"INV-202612-0901", "INV-202612-0902"} {
		invoice := models.Invoice{Number: number, TeamID: &s.team.ID, PlanID: s.pro.ID, PlanName: "Pro", Period: "monthly",
			Kind: "renewal", Status: models.InvoiceUnpaid, Amount: 99000}
		s.Require().Nil(facades.Orm().Query().Create(&invoice))
		outcome, err := s.billing.MarkPaidByHand(&invoice, "bank transfer")
		s.Require().Nil(err)
		s.Contains([]string{services.PaymentOutcomePaid, services.PaymentOutcomeSuperseded}, outcome)
		var paid models.Invoice
		s.Require().Nil(facades.Orm().Query().Where("id", invoice.ID).First(&paid))
		s.Equal(models.InvoicePaid, paid.Status)
		s.Equal("manual:"+number, *paid.GatewayReference)
	}
}

func (s *BillingTestSuite) TestRetryRecoversTheOriginalGatewayAttempt() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().NoError(err)
	s.tripay.mu.Lock()
	s.tripay.loseCreateReply = true
	s.tripay.mu.Unlock()

	s.Require().Error(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))
	pending := s.lastInvoice()
	s.Require().NotNil(pending.PendingPaymentGateway)
	s.Require().NoError(s.billing.Pay(s.owner, s.team, pending, "BRIVA"))
	recovered := s.lastInvoice()
	s.Require().NotNil(recovered.GatewayReference)
	s.Equal("T0001REF0001", *recovered.GatewayReference)
	s.Equal(1, recovered.Attempts)
	s.Nil(recovered.PendingPaymentGateway)
	s.tripay.mu.Lock()
	s.Len(s.tripay.created, 1)
	s.tripay.mu.Unlock()
}

// A deleted team leaves its invoices as the record, but not while a
// payment may still land on it.
func (s *BillingTestSuite) TestDeletedTeamKeepsItsInvoices() {
	teams := services.NewTeamService()
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.ErrorIs(teams.DeleteTeam(s.owner, s.team), services.ErrTeamOpenPayment)

	body := s.callbackBody(invoice.Number+"-1", "T0001KEEP", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()
	s.Require().Nil(teams.DeleteTeam(s.owner, s.team))

	var kept models.Invoice
	s.Require().Nil(facades.Orm().Query().Where("id", invoice.ID).FirstOrFail(&kept))
	s.Nil(kept.TeamID)
	s.Require().NotNil(kept.TeamName)
	s.Equal("Acme", *kept.TeamName)
	s.Equal(models.InvoicePaid, kept.Status)
	s.Equal([]string{"callback:paid"}, s.paymentEvents(invoice))
}

// A payment that lands after its team is gone is kept for a refund.
func (s *BillingTestSuite) TestPaymentAfterTeamIsGoneIsFlaggedForRefund() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	_, err = facades.Orm().Query().Model(&models.Invoice{}).Where("id", invoice.ID).Update("status", models.InvoiceCanceled)
	s.Require().Nil(err)
	s.Require().Nil(services.NewTeamService().DeleteTeam(s.owner, s.team))

	body := s.callbackBody(invoice.Number+"-1", "T0001LOST", "PAID", 99000)
	s.callback(body, sign(string(body))).AssertOk()

	var kept models.Invoice
	s.Require().Nil(facades.Orm().Query().Where("id", invoice.ID).FirstOrFail(&kept))
	s.Nil(kept.TeamID)
	s.Equal(models.InvoiceCanceled, kept.Status)
	s.Equal([]string{"callback:orphaned"}, s.paymentEvents(invoice))
}

// An admin's grant, end or void and its audit row commit together: no
// change without its row.
func (s *BillingTestSuite) TestAdminBillingChangesNeedTheirAuditRow() {
	lost := errors.New("audit row lost")
	fail := func(orm.Query) error { return lost }

	invoice, err := s.billing.Checkout(s.owner, s.team, s.lite.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.ErrorIs(s.billing.VoidInvoice(invoice, fail), lost)
	s.Equal(models.InvoiceUnpaid, s.lastInvoice().Status)

	s.ErrorIs(s.billing.Grant(s.team, s.pro.ID, 30, fail), lost)
	services.ForgetBillingCache()
	s.Equal(services.BillingFree, s.billing.Status(s.team).State)

	s.Require().Nil(s.billing.Grant(s.team, s.pro.ID, 30, nil))
	s.ErrorIs(s.billing.End(s.team, fail), lost)
	services.ForgetBillingCache()
	s.Equal(services.BillingActive, s.billing.Status(s.team).State)
}

// TriPay may deliver the same callback several times at once: the plan is
// extended once, one paid event and one notification are recorded.
func (s *BillingTestSuite) TestSimultaneousCallbacksPayOnce() {
	invoice, err := s.billing.Checkout(s.owner, s.team, s.pro.ID, models.PeriodMonthly)
	s.Require().Nil(err)
	s.Require().Nil(s.billing.Pay(s.owner, s.team, invoice, "BRIVA"))
	body := s.callbackBody(invoice.Number+"-1", "T0001REF0001", "PAID", 99000)
	signature := sign(string(body))
	header := func(name string) string {
		if name == "X-Callback-Signature" {
			return signature
		}
		return "payment_status"
	}

	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = s.billing.HandleCallback("tripay", body, header, "127.0.0.1")
		}()
	}
	wg.Wait()
	for _, err := range errs {
		s.Nil(err)
	}

	events := s.paymentEvents(invoice)
	paid := 0
	for _, event := range events {
		if event == "callback:paid" {
			paid++
		}
	}
	s.Equal(1, paid, events)
	s.Equal(models.InvoicePaid, s.lastInvoice().Status)
	services.ForgetBillingCache()
	ends := s.billing.Status(s.team).Subscription.EndsAt.StdTime()
	s.InDelta(30, ends.Sub(carbon.Now().StdTime()).Hours()/24, 1.5, "one month, not eight")
	count, err := facades.Orm().Query().Model(&models.Notification{}).Where("type", "billing.paid").Count()
	s.Require().Nil(err)
	s.Equal(int64(1), count)
}
