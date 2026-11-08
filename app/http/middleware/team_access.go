package middleware

import (
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type teamAccess struct {
}

// TeamAccess resolves {team} to a membership-checked current team (§4.3, D6).
func TeamAccess() http.Middleware {
	return &teamAccess{}
}

func (r *teamAccess) Signature() string {
	return "team_access"
}

func (r *teamAccess) Handle(ctx http.Context) {
	user := support.User(ctx)
	if user == nil {
		ctx.Response().Redirect(http.StatusFound, "/login").Render()
		return
	}

	id, err := strconv.ParseUint(ctx.Request().Route("team"), 10, 64)
	if err != nil {
		denyTeamAccess(ctx)
		return
	}

	var team models.Team
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&team); err != nil {
		denyTeamAccess(ctx)
		return
	}

	if !services.IsMember(&team, user) {
		denyTeamAccess(ctx)
		return
	}

	// D6: the URL is the team context; remember it for /dashboard redirects.
	if user.CurrentTeamID != team.ID {
		_ = services.NewTeamService().SwitchTeam(user, &team)
	}

	ctx.WithValue("team", &team)
	ctx.WithValue("teamPermissions", services.PermissionsFor(&team, user).Map())
	ctx.Request().Next()
}

func denyTeamAccess(ctx http.Context) {
	_ = app.NewInertiaError(ctx, http.StatusForbidden).Render()
}
