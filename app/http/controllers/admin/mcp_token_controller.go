package admin

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// McpTokenController is /admin/mcp: the admin's tokens for the read-only
// MCP endpoint. Each admin sees and revokes only their own.
type McpTokenController struct{}

func NewMcpTokenController() *McpTokenController {
	return &McpTokenController{}
}

func (r *McpTokenController) Index(ctx http.Context) http.Response {
	admin := support.Admin(ctx)
	var tokens []models.AdminMcpToken
	if err := facades.Orm().Query().Where("admin_id", admin.ID).OrderByDesc("id").Find(&tokens); err != nil {
		return views.RenderFailure(ctx, "find rows", err)
	}

	data := views.McpTokensData{Endpoint: support.AppURL() + "/api/mcp"}
	if session := ctx.Request().Session(); session != nil {
		data.RawToken, _ = session.Pull("flash.mcp_token").(string)
	}
	for _, token := range tokens {
		data.Rows = append(data.Rows, views.McpTokenRow{
			ID: token.ID, Name: token.Name, SqlAccess: token.SqlAccess,
			CreatedAt:  support.AdminStamp(token.CreatedAt, "Y-m-d H:i"),
			LastUsedAt: support.AdminStamp(token.LastUsedAt, "Y-m-d H:i"),
			ExpiresAt:  support.AdminStamp(token.ExpiresAt, "Y-m-d"),
			Expired:    token.ExpiresAt == nil || token.ExpiresAt.Lt(carbon.Now()),
		})
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.mcp.title")
	p.Subtitle = p.T("admin.mcp.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminMcpTokens(p, data))
}

func (r *McpTokenController) Documentation(ctx http.Context) http.Response {
	p := views.NewAdminPage(ctx)
	p.Title = p.T("developers.mcp.title")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("admin.mcp.title"), Href: "/admin/mcp"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.McpDocumentation(p, support.AppURL()+"/api/mcp"))
}

func (r *McpTokenController) Store(ctx http.Context) http.Response {
	back := ctx.Response().Redirect(http.StatusFound, "/admin/mcp")
	validator, err := ctx.Request().Validate(map[string]any{"name": "required|string|max:100"})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return back
	}
	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return back
	}
	if strings.TrimSpace(ctx.Request().Input("name")) == "" {
		support.FlashErrors(ctx, map[string]string{"name": "admin.mcp.name_required"})
		return back
	}

	admin := support.Admin(ctx)
	sqlAccess := ctx.Request().Input("sql_access") == "true"
	raw, token, err := services.CreateMcpToken(admin, strings.TrimSpace(ctx.Request().Input("name")), sqlAccess)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("create mcp token: %v", err))
		support.FlashError(ctx, "app.errors.server")
		return back
	}
	props := map[string]any{"name": token.Name, "sql_access": token.SqlAccess}
	if err := services.Log(ctx, "admin.mcp_token_created", "", nil, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashMcpToken(ctx, raw)
	support.FlashSuccess(ctx, "admin.mcp.created")

	return back
}

func (r *McpTokenController) Destroy(ctx http.Context) http.Response {
	admin := support.Admin(ctx)
	id, _ := strconv.ParseUint(ctx.Request().Route("token"), 10, 64)
	var token models.AdminMcpToken
	if err := facades.Orm().Query().Where("id", id).Where("admin_id", admin.ID).First(&token); err != nil || token.ID == 0 {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if _, err := facades.Orm().Query().Where("id", token.ID).Delete(&models.AdminMcpToken{}); err != nil {
		facades.Log().Error(fmt.Sprintf("revoke mcp token: %v", err))
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/mcp")
	}
	if err := services.Log(ctx, "admin.mcp_token_revoked", "", nil, nil, map[string]any{"name": token.Name}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "admin.mcp.revoked")

	return ctx.Response().Redirect(http.StatusFound, "/admin/mcp")
}
