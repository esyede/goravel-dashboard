package services

import (
	"fmt"
	"strconv"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

// LoginGuardSettings are the abuse guards for login and registration:
// rate limits, email budgets, bot traps and the MX check, plus the link
// lifetimes, the 2FA step and the admin login limits. They live on
// Settings › System and apply to the next request, no restart needed.
var LoginGuardSettings = []SettingField{
	{Key: "login.limit_email_10m", Kind: KindInt, Default: "5", Min: 1, Max: 1000},
	{Key: "login.limit_email_hour", Kind: KindInt, Default: "10", Min: 1, Max: 1000},
	{Key: "login.limit_email_day", Kind: KindInt, Default: "20", Min: 1, Max: 10000},
	{Key: "login.limit_ip_10m", Kind: KindInt, Default: "20", Min: 1, Max: 10000},
	{Key: "login.limit_ip_day", Kind: KindInt, Default: "100", Min: 1, Max: 100000},
	// Each form has its own email budget per UTC day. 0 = no cap.
	{Key: "login.daily_cap", Kind: KindInt, Default: "1000", Min: 0, Max: 1000000},
	{Key: "login.signup_daily_cap", Kind: KindInt, Default: "250", Min: 0, Max: 1000000},
	// A form posted sooner than this after the page was shown is a bot's.
	{Key: "login.min_fill_seconds", Kind: KindInt, Default: "2", Min: 0, Max: 60},
	{Key: "login.check_mx", Kind: KindBool, Default: "true"},
	// How long a member login, signup or admin login link works, and an
	// email-change confirmation (the new mailbox may be opened later).
	{Key: "login.link_minutes", Kind: KindInt, Default: "15", Min: 5, Max: 1440},
	{Key: "login.email_change_minutes", Kind: KindInt, Default: "30", Min: 5, Max: 10080},
	// The 2FA step after a login link: how long it waits, the wrong codes
	// one challenge allows, and the guesses per account across challenges.
	{Key: "login.two_factor_minutes", Kind: KindInt, Default: "10", Min: 2, Max: 60},
	{Key: "login.two_factor_attempts", Kind: KindInt, Default: "5", Min: 1, Max: 20},
	{Key: "login.two_factor_account_hour", Kind: KindInt, Default: "10", Min: 1, Max: 1000},
	{Key: "login.two_factor_account_day", Kind: KindInt, Default: "20", Min: 1, Max: 10000},
	// The admin login's own buckets (route_service_provider.go).
	{Key: "login.admin_email_ip_10m", Kind: KindInt, Default: "5", Min: 1, Max: 1000},
	{Key: "login.admin_email_hour", Kind: KindInt, Default: "30", Min: 1, Max: 1000},
	{Key: "login.admin_ip_10m", Kind: KindInt, Default: "20", Min: 1, Max: 10000},
}

// StartTwoFactorChallenge opens the 2FA step with the Login protection
// lifetime and wrong codes allowed.
func StartTwoFactorChallenge(ctx http.Context, accountType string, id uint) {
	settings := NewSettingsService()
	support.StartTwoFactorChallenge(ctx, accountType, id,
		settings.Int(ctx, "login.two_factor_minutes"), settings.Int(ctx, "login.two_factor_attempts"))
}

// LoginHoneypotField is a form field people never see or fill (hidden off
// screen, out of the tab order); a bot filling every input does.
const LoginHoneypotField = "contact_fax"

// loginFormStampKey is when the member login form was last shown to the
// session (Unix seconds).
const loginFormStampKey = "login.form_at"

// LoginBotChecks reports whether the timing and MX checks run: on, except
// under APP_ENV=testing, where suites post without loading the form first
// (http.bot_checks; the tests of the checks switch it on).
func LoginBotChecks() bool {
	return facades.Config().GetBool("http.bot_checks", true)
}

// StampLoginForm records that the login form was shown to this session.
func StampLoginForm(ctx http.Context) {
	if session := ctx.Request().Session(); session != nil {
		session.Put(loginFormStampKey, strconv.FormatInt(time.Now().Unix(), 10))
	}
}

// LoginHoneypotFilled reports a post whose hidden trap field has a value.
func LoginHoneypotFilled(ctx http.Context) bool {
	return ctx.Request().Input(LoginHoneypotField) != ""
}

// LoginPostedTooFast reports a post sent before login.min_fill_seconds had
// passed since the form was shown, or without the form ever being shown to
// this session.
func LoginPostedTooFast(ctx http.Context) bool {
	least := NewSettingsService().Int(ctx, "login.min_fill_seconds")
	if least <= 0 || !LoginBotChecks() {
		return false
	}
	session := ctx.Request().Session()
	if session == nil {
		return true
	}
	shown, err := strconv.ParseInt(fmt.Sprint(session.Get(loginFormStampKey, "")), 10, 64)
	if err != nil {
		return true
	}

	return time.Since(time.Unix(shown, 0)) < time.Duration(least)*time.Second
}

type MailForm string

const (
	LoginMail  MailForm = "login"
	SignupMail MailForm = "signup"
)

func (form MailForm) dailyCap(ctx http.Context) int {
	key := "login.daily_cap"
	if form == SignupMail {
		key = "login.signup_daily_cap"
	}
	return NewSettingsService().Int(ctx, key)
}

func (form MailForm) dailyKey() string {
	return string(form) + "-mail:count:" + time.Now().UTC().Format("2006-01-02")
}

// ReserveMail spends one email from this form's budget for the UTC day.
func ReserveMail(ctx http.Context, form MailForm) bool {
	limit := form.dailyCap(ctx)
	if limit <= 0 {
		return true
	}

	count, err := facades.Cache().Increment(form.dailyKey())
	if err != nil {
		facades.Log().Error(fmt.Sprintf("%s email budget: %v", form, err))
		return true // a broken cache must not stop every login
	}
	if count <= int64(limit) {
		return true
	}

	if count == int64(limit)+1 {
		facades.Log().Error(fmt.Sprintf("%s: the daily email cap of %d is reached; further emails are refused until 00:00 UTC", form, limit))
		action := "auth." + string(form) + "_mail_cap_reached"
		if err := Log(ctx, action, "", nil, nil, map[string]any{"cap": limit}); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}
	return false
}

// MailRefusalsToday counts requests refused after this form's budget was spent.
func MailRefusalsToday(form MailForm) int64 {
	limit := form.dailyCap(nil)
	if limit <= 0 {
		return 0
	}
	count, err := facades.Cache().Increment(form.dailyKey(), 0)
	if err != nil {
		return 0
	}
	return max(count-int64(limit), 0)
}
