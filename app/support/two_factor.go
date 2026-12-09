package support

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/support/carbon"
)

// StartTwoFactorChallenge stores the pending_2fa state (I16). The account type
// ("user" or "admin") travels with the id so /login/2fa serves both sides.
// The deadline and the wrong codes allowed are fixed when the step starts,
// so a setting changed mid-challenge does not move them.
func StartTwoFactorChallenge(ctx http.Context, accountType string, id uint, minutes, attempts int) {
	session := ctx.Request().Session()
	if session == nil {
		return
	}

	deadline := carbon.Now().AddMinutes(max(minutes, 1)).Timestamp()
	session.Forget("pending_2fa_attempts")
	session.Put("pending_2fa", accountType+":"+strconv.FormatUint(uint64(id), 10)+":"+
		strconv.FormatInt(deadline, 10)+":"+strconv.Itoa(max(attempts, 1)))
}

// twoFactorState is the stored challenge: type, id, deadline (Unix seconds)
// and the wrong codes allowed.
func twoFactorState(ctx http.Context) (string, uint, int64, int, bool) {
	raw, _ := ctx.Request().Session().Get("pending_2fa").(string)
	parts := strings.Split(raw, ":")
	if len(parts) != 4 {
		return "", 0, 0, 0, false
	}

	id, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil || id == 0 {
		return "", 0, 0, 0, false
	}
	deadline, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", 0, 0, 0, false
	}
	allowed, err := strconv.Atoi(parts[3])
	if err != nil {
		return "", 0, 0, 0, false
	}

	return parts[0], uint(id), deadline, allowed, true
}

// TwoFactorChallenge returns the pending account; ok is false when the state is
// missing or past its deadline (I16).
func TwoFactorChallenge(ctx http.Context) (string, uint, bool) {
	session := ctx.Request().Session()
	if session == nil {
		return "", 0, false
	}

	accountType, id, deadline, _, ok := twoFactorState(ctx)
	if !ok {
		return "", 0, false
	}
	if carbon.Now().Timestamp() > deadline {
		session.Forget("pending_2fa")
		return "", 0, false
	}

	if accountType != "user" && accountType != "admin" {
		return "", 0, false
	}

	return accountType, id, true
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

	allowed := 1
	if _, _, _, stored, ok := twoFactorState(ctx); ok {
		allowed = stored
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

	if attempts >= allowed {
		ClearTwoFactorChallenge(ctx)
		return true
	}

	session.Put("pending_2fa_attempts", attempts)

	return false
}
