package services

import (
	"fmt"
	"strconv"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

// LoginGuardSettings are the abuse guards of the member login form (the
// only public form that sends mail to any address): rate limits, the daily
// budget of login mails, the bot traps and the MX check; plus the link
// lifetimes, the 2FA step and the admin login limits. They live on
// Settings › System and apply to the next request, no restart needed.
var LoginGuardSettings = []SettingField{
	{Key: "login.limit_email_10m", Kind: KindInt, Default: "5", Min: 1, Max: 1000},
	{Key: "login.limit_email_hour", Kind: KindInt, Default: "10", Min: 1, Max: 1000},
	{Key: "login.limit_email_day", Kind: KindInt, Default: "20", Min: 1, Max: 10000},
	{Key: "login.limit_ip_10m", Kind: KindInt, Default: "20", Min: 1, Max: 10000},
	{Key: "login.limit_ip_day", Kind: KindInt, Default: "100", Min: 1, Max: 100000},
	// The whole app's login mails per day (UTC): a fixed worst case on what
	// a flood from many addresses can cost. 0 = no cap.
	{Key: "login.daily_cap", Kind: KindInt, Default: "1000", Min: 0, Max: 1000000},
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

// loginMailCountKey counts the day's login mails (UTC date).
func loginMailCountKey(day time.Time) string {
	return "login-mail:count:" + day.UTC().Format("2006-01-02")
}

// TakeLoginMail spends one login mail from the day's budget
// (login.daily_cap): false once the budget is spent. The first refusal of
// the day is logged and recorded in the activity log; LoginCapReachedToday
// shows it on the admin dashboard.
//
// The count lives in the cache store: with the default per-process memory
// store each instance has its own count, and a restart starts it over.
func TakeLoginMail(ctx http.Context) bool {
	limit := NewSettingsService().Int(ctx, "login.daily_cap")
	if limit <= 0 {
		return true
	}

	count, err := facades.Cache().Increment(loginMailCountKey(time.Now()))
	if err != nil {
		facades.Log().Error(fmt.Sprintf("login mail budget: %v", err))
		return true // a broken cache must not stop every login
	}
	if count <= int64(limit) {
		return true
	}

	if count == int64(limit)+1 {
		facades.Log().Error(fmt.Sprintf("login mail: the daily cap of %d mails is reached; further login links are refused until 00:00 UTC (Settings › System › Login protection)", limit))
		if err := Log(ctx, "auth.login_mail_cap_reached", "", nil, nil, map[string]any{"cap": limit}); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	return false
}

// LoginCapReachedToday reports whether today's login mail budget is spent:
// the number of mails refused so far (0 = none).
func LoginCapReachedToday() int64 {
	limit := NewSettingsService().Int(nil, "login.daily_cap")
	if limit <= 0 {
		return 0
	}
	// Adding 0 reads the counter the same way on every cache store (the
	// memory store keeps it as a pointer).
	count, err := facades.Cache().Increment(loginMailCountKey(time.Now()), 0)
	if err != nil {
		return 0
	}

	return max(count-int64(limit), 0)
}
