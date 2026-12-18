package api

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

type MeController struct {
}

func NewMeController() *MeController {
	return &MeController{}
}

// Me returns the token owner profile and the token's team (§6).
func (r *MeController) Me(ctx http.Context) http.Response {
	user := actor(ctx)
	token, _ := ctx.Value("api_token").(*models.ApiToken)

	var team models.Team
	if err := facades.Orm().Query().Where("id", token.TeamID).FirstOrFail(&team); err != nil {
		facades.Log().Error("api me: team: " + err.Error())
		return errorResponse(ctx, http.StatusInternalServerError, "server_error", nil)
	}

	return ctx.Response().Json(http.StatusOK, data(map[string]any{
		"id":     user.ID,
		"name":   user.Name,
		"email":  user.Email,
		"locale": user.Locale,
		"team": map[string]any{
			"id":   team.ID,
			"name": team.Name,
		},
	}))
}
