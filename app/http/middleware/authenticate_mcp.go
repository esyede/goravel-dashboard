package middleware

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/http/limit"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/services"
	"goravel/app/support"
)

type authenticateMcp struct{}

// AuthenticateMcp guards /api/mcp with an admin's MCP token: 401 without a
// working one, 403 for a browser page of another site (DNS rebinding), 429
// past mcp.rate_per_minute for the token.
func AuthenticateMcp() http.Middleware {
	return &authenticateMcp{}
}

func (r *authenticateMcp) Signature() string {
	return "authenticate_mcp"
}

func mcpRefusal(ctx http.Context, status int, message string) {
	ctx.Response().Json(status, map[string]any{
		"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32001, "message": message},
	}).Render()
}

func (r *authenticateMcp) Handle(ctx http.Context) {
	if origin := ctx.Request().Header("Origin"); origin != "" && strings.TrimSuffix(origin, "/") != support.AppURL() {
		mcpRefusal(ctx, http.StatusForbidden, "origin not allowed")
		return
	}
	raw := ""
	if header := ctx.Request().Header("Authorization"); strings.HasPrefix(header, "Bearer ") {
		raw = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	token, admin, err := services.AuthenticateMcpToken(raw)
	if err != nil {
		ctx.Response().Header("WWW-Authenticate", "Bearer")
		mcpRefusal(ctx, http.StatusUnauthorized, "a valid MCP token is required")
		return
	}

	if !admin.IsPlatformOperator() || (services.AdminMFARequired(ctx) && admin.TOTPConfirmedAt == nil) {
		mcpRefusal(ctx, http.StatusForbidden, "operator access denied")
		return
	}

	perMinute := max(services.NewSettingsService().Int(nil, "mcp.rate_per_minute"), 1)
	key := fmt.Sprintf("mcp:%d:%d", perMinute, token.ID)
	_, _, reset, ok, err := limit.PerMinute(perMinute).GetStore().Take(ctx, key)
	if err != nil {
		facades.Log().Error("mcp rate: " + err.Error())
		mcpRefusal(ctx, http.StatusServiceUnavailable, "rate limiter unavailable")
		return
	} else if !ok {
		resetAt := carbon.FromTimestampNano(int64(reset)).SetTimezone(carbon.UTC)
		ctx.Response().Header("Retry-After", strconv.FormatInt(max(carbon.Now().DiffInSeconds(resetAt), 1), 10))
		mcpRefusal(ctx, http.StatusTooManyRequests, "too many requests")
		return
	}

	services.TouchMcpToken(token)
	ctx.WithValue("mcp_token", token)
	ctx.WithValue("mcp_admin", admin)
	ctx.Request().Next()
}
