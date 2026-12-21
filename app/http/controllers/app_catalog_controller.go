package controllers

import (
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// AppCatalogController is a team's Apps page (/teams/{team}/apps): every
// member sees the applications the admin offers; the owner and admins
// switch them on and off for the whole team. Switching one off hides it
// and keeps its data.
type AppCatalogController struct{}

func NewAppCatalogController() *AppCatalogController {
	return &AppCatalogController{}
}

func (r *AppCatalogController) Index(ctx http.Context) http.Response {
	team := support.Team(ctx)
	role, _ := ctx.Value("teamRole").(string)
	on := services.SwitchedOnApps(team)

	var cards []views.AppCard
	for _, app := range services.Apps {
		if !services.AppOffered(ctx, app.Key) {
			continue
		}
		allowed := services.TeamAllows(ctx, team, app.Capability())
		cards = append(cards, views.AppCard{
			Key: app.Key, Icon: app.Icon, URL: app.URL(team.ID),
			Allowed: allowed, Enabled: allowed && slices.Contains(on, app.Key),
		})
	}

	p := views.NewPage(ctx)
	p.Title = p.T("apps.catalog.title")
	p.Subtitle = p.T("apps.catalog.subtitle")
	p.Crumbs = []views.Crumb{{Label: team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.Title}}
	data := views.AppCatalogData{
		Cards:      cards,
		Manages:    services.RolePermissions(role).ManageSettings,
		CanUpgrade: role == services.RoleOwner && p.Feature(services.FeatureBilling),
	}

	return views.Render(ctx, http.StatusOK, views.AppCatalog(p, data))
}

// Store switches the app on for the team.
func (r *AppCatalogController) Store(ctx http.Context) http.Response {
	team, user := support.Team(ctx), support.User(ctx)
	page := fmt.Sprintf("/teams/%d/apps", team.ID)
	if !services.Allows(services.AbilityManageSettings, team, user) {
		support.FlashError(ctx, "team.forbidden")
		return ctx.Response().Redirect(http.StatusSeeOther, page)
	}
	key := ctx.Request().Route("app")
	var app *services.AppSpec
	for _, available := range services.AvailableApps(ctx, team) {
		if available.Key == key {
			app = &available
			break
		}
	}
	if app == nil {
		support.FlashError(ctx, "apps.catalog.unavailable")
		return ctx.Response().Redirect(http.StatusSeeOther, page)
	}

	enabled, err := services.EnableApp(team, user, app.Key)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusSeeOther, page)
	}
	if enabled {
		logApp(ctx, "app.enabled", team, app.Key)
	}
	support.FlashSuccess(ctx, "apps.catalog.enabled")

	return ctx.Response().Redirect(http.StatusSeeOther, app.URL(team.ID))
}

// Destroy switches the app off for the team; its data stays.
func (r *AppCatalogController) Destroy(ctx http.Context) http.Response {
	team, user := support.Team(ctx), support.User(ctx)
	page := fmt.Sprintf("/teams/%d/apps", team.ID)
	app, ok := services.AppSpecOf(ctx.Request().Route("app"))
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.Allows(services.AbilityManageSettings, team, user) {
		support.FlashError(ctx, "team.forbidden")
		return views.Redirect(ctx, page)
	}

	disabled, err := services.DisableApp(team, app.Key)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, page)
	}
	if disabled {
		logApp(ctx, "app.disabled", team, app.Key)
	}
	support.FlashSuccess(ctx, "apps.catalog.disabled")

	return views.Redirect(ctx, page)
}

// logApp records an action in a team app; a failed write is logged, never
// shown.
func logApp(ctx http.Context, action string, team *models.Team, app string, props ...map[string]any) {
	properties := map[string]any{"app": app}
	for _, extra := range props {
		for key, value := range extra {
			properties[key] = value
		}
	}
	if err := services.Log(ctx, action, "team", &team.ID, &team.ID, properties); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
}
