package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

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

	services.NewApiTokenService().Touch(token)

	ctx.WithValue("api_token", token)
	ctx.WithValue("api_user", user)
	ctx.Request().Next()
}
