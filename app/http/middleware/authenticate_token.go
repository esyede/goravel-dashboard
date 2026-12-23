package middleware

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/http/limit"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type authenticateToken struct {
}

// AuthenticateToken guards the public API with a Bearer credential (D13, I15):
// no session cookies, 401 for missing/revoked/expired tokens.
func AuthenticateToken() http.Middleware {
	return &authenticateToken{}
}

func (r *authenticateToken) Signature() string {
	return "authenticate_token"
}

func (r *authenticateToken) Handle(ctx http.Context) {
	raw := ""
	if header := ctx.Request().Header("Authorization"); strings.HasPrefix(header, "Bearer ") {
		raw = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}

	token, user, err := services.NewApiTokenService().Authenticate(raw)
	if err != nil && !support.IsLangKey(err.Error()) {
		// The database, not the token: a client must not drop a good token.
		facades.Log().Error("api token: " + err.Error())
		ctx.Response().Header("Retry-After", "5")
		ctx.Response().Json(http.StatusServiceUnavailable, support.APIErrorBody(
			"server_error", facades.Lang(ctx).Get("api.errors.server_error"), nil,
		)).Render()
		return
	}
	if err != nil {
		ctx.Response().Json(http.StatusUnauthorized, support.APIErrorBody(
			"unauthorized", facades.Lang(ctx).Get("api.errors.unauthorized"), nil,
		)).Render()
		return
	}

	// The token's team must (still) be entitled to the API (D24).
	var team models.Team
	if err := facades.Orm().Query().Where("id", token.TeamID).First(&team); err != nil || !services.TeamAllows(ctx, &team, services.FeatureAPI) {
		ctx.Response().Json(http.StatusForbidden, support.APIErrorBody(
			"not_entitled", facades.Lang(ctx).Get("api.errors.not_entitled"), nil,
		)).Render()
		return
	}

	// Its creator must still hold manage_settings in the team, the right
	// tokens are minted under. A role change or removal revokes them too, but
	// a token minted while a demotion was landing, or a membership changed
	// outside the team screens, would otherwise outlive the right.
	if !services.Allows(services.AbilityManageSettings, &team, user) {
		if err := services.NewApiTokenService().RevokeForUser(user.ID, team.ID); err != nil {
			facades.Log().Error("revoke api tokens of a member without manage_settings: " + err.Error())
		}
		ctx.Response().Json(http.StatusUnauthorized, support.APIErrorBody(
			"unauthorized", facades.Lang(ctx).Get("api.errors.unauthorized"), nil,
		)).Render()
		return
	}

	if !takeTeamRate(ctx, &team) {
		return
	}

	services.NewApiTokenService().Touch(token)

	ctx.WithValue("api_token", token)
	ctx.WithValue("api_user", user)
	ctx.Request().Next()
}

// takeTeamRate spends one of the requests a minute shared by all of the
// team's tokens (TeamLimit LimitAPITeamRate), on top of each token's own
// "api" throttle. Over it, the answer is the throttle's 429 with the team's
// numbers in the X-RateLimit headers, which replace the per-token ones the
// outer throttle set.
func takeTeamRate(ctx http.Context, team *models.Team) bool {
	perMinute := max(services.TeamLimit(team, services.LimitAPITeamRate), 1)
	// The size is part of the key: a changed limit starts a fresh bucket.
	key := fmt.Sprintf("api:team:%d:%d", perMinute, team.ID)
	tokens, remaining, reset, ok, err := limit.PerMinute(perMinute).GetStore().Take(ctx, key)
	if err != nil {
		facades.Log().Error("api team rate: " + err.Error())
		ctx.Response().Header("Retry-After", "5")
		ctx.Response().Json(http.StatusServiceUnavailable, support.APIErrorBody(
			"server_error", facades.Lang(ctx).Get("api.errors.server_error"), nil,
		)).Render()
		return false
	}
	if ok {
		return true
	}

	resetAt := carbon.FromTimestampNano(int64(reset)).SetTimezone(carbon.UTC)
	ctx.Response().Header("X-RateLimit-Limit", strconv.FormatUint(tokens, 10))
	ctx.Response().Header("X-RateLimit-Remaining", strconv.FormatUint(remaining, 10))
	ctx.Response().Header("X-RateLimit-Reset", strconv.FormatInt(resetAt.Timestamp(), 10))
	ctx.Response().Header("Retry-After", strconv.FormatInt(carbon.Now().DiffInSeconds(resetAt), 10))
	ctx.Response().Json(http.StatusTooManyRequests, support.APIErrorBody(
		"rate_limited", facades.Lang(ctx).Get("api.errors.rate_limited"), nil,
	)).Render()

	return false
}
