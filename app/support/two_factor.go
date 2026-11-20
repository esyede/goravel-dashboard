package support

import (
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/http"
)

// TwoFactorTTL is the pending_2fa session lifetime (I16).
const TwoFactorTTL = 10 * time.Minute

// TwoFactorMaxAttempts wrong codes burn the challenge (brute-force guard, I16).
const TwoFactorMaxAttempts = 5

// StartTwoFactorChallenge stores the pending_2fa state (I16). The account type
// ("user" or "admin") travels with the id so /login/2fa serves both sides.
func StartTwoFactorChallenge(ctx http.Context, accountType string, id uint) {
	session := ctx.Request().Session()
	if session == nil {
		return
	}

	session.Forget("pending_2fa_attempts")
	session.Put("pending_2fa", accountType+":"+strconv.FormatUint(uint64(id), 10)+":"+strconv.FormatInt(time.Now().Unix(), 10))
}

// TwoFactorChallenge returns the pending account; ok is false when the state is
// missing or older than TwoFactorTTL (I16).
func TwoFactorChallenge(ctx http.Context) (string, uint, bool) {
	session := ctx.Request().Session()
	if session == nil {
		return "", 0, false
	}

	raw, _ := session.Get("pending_2fa").(string)
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return "", 0, false
	}

	id, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil || id == 0 {
		return "", 0, false
	}

	at, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || time.Since(time.Unix(at, 0)) > TwoFactorTTL {
		session.Forget("pending_2fa")
		return "", 0, false
	}

	if parts[0] != "user" && parts[0] != "admin" {
		return "", 0, false
	}

	return parts[0], uint(id), true
}

// ClearTwoFactorChallenge drops the pending state after a successful challenge.
func ClearTwoFactorChallenge(ctx http.Context) {
	if session := ctx.Request().Session(); session != nil {
		session.Forget("pending_2fa")
		session.Forget("pending_2fa_attempts")
	}
}

// RecordTwoFactorFailure counts a wrong code and reports true once the
// challenge is burnt — the account must request a new magic link.
func RecordTwoFactorFailure(ctx http.Context) bool {
	session := ctx.Request().Session()
	if session == nil {
		return true
	}

	attempts := 1
	switch value := session.Get("pending_2fa_attempts").(type) {
	case int:
		attempts += value
	case float64:
		attempts += int(value)
	case string:
		if parsed, err := strconv.Atoi(value); err == nil {
			attempts += parsed
		}
	}

	if attempts >= TwoFactorMaxAttempts {
		ClearTwoFactorChallenge(ctx)
		return true
	}

	session.Put("pending_2fa_attempts", attempts)

	return false
}
