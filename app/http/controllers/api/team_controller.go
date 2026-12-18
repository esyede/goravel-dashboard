package api

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
)

type TeamController struct {
}

func NewTeamController() *TeamController {
	return &TeamController{}
}

// Show returns the token's team detail (§6); a foreign {team} is a 404.
func (r *TeamController) Show(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	membersCount, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Count()
	if err != nil {
		facades.Log().Error("api team: count members: " + err.Error())
		return errorResponse(ctx, http.StatusInternalServerError, "server_error", nil)
	}

	return ctx.Response().Json(http.StatusOK, data(map[string]any{
		"id":            team.ID,
		"name":          team.Name,
		"owner_id":      team.OwnerID,
		"members_count": membersCount,
		"created_at":    team.CreatedAt,
	}))
}

// Members lists the team's members with their current permissions (§6).
func (r *TeamController) Members(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	var rows []struct {
		ID       uint
		Name     string
		Email    string
		Role     string
		JoinedAt *carbon.DateTime
	}
	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Count()
	if err != nil {
		return errorResponse(ctx, http.StatusInternalServerError, "server_error", nil)
	}
	current := page(ctx)
	start, end := paginate(int(total), current, perPage)
	if start < end {
		if err := facades.Orm().Query().Table("team_user tu").
			Join("JOIN users u ON u.id = tu.user_id").
			Select("u.id", "u.name", "u.email", "tu.role", "tu.created_at AS joined_at").
			Where("tu.team_id = ?", team.ID).OrderBy("tu.id").Offset(start).Limit(end - start).Get(&rows); err != nil {
			return errorResponse(ctx, http.StatusInternalServerError, "server_error", nil)
		}
	}

	members := make([]map[string]any, 0, end-start)
	for _, row := range rows {
		members = append(members, map[string]any{
			"id":          row.ID,
			"name":        row.Name,
			"email":       row.Email,
			"owner":       row.ID == team.OwnerID,
			"role":        row.Role,
			"permissions": services.RolePermissions(row.Role).Map(),
			"joined_at":   row.JoinedAt,
		})
	}

	return ctx.Response().Json(http.StatusOK, list(members, current, perPage, int(total)))
}
