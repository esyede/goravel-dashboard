package admin

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	appsupport "goravel/app/support"
)

const teamsPerPage = 20

// TeamController gives the panel read-only visibility into teams (§6, M7-1):
// without it team names across the panel are dead ends and inspection means
// impersonation. Team data is never mutated here.
type TeamController struct {
}

func NewTeamController() *TeamController {
	return &TeamController{}
}

// teamRow is one rendered row of the team list (M7-1).
type teamRow struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	OwnerID   uint   `json:"ownerId"`
	OwnerName string `json:"ownerName"`
	Members   int64  `json:"members"`
	Projects  int64  `json:"projects"`
	CreatedAt string `json:"createdAt"`
}

// Index renders the searchable team list (§6).
func (r *TeamController) Index(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))

	where, args := "1 = 1", []any{}
	if query != "" {
		where, args = "LOWER(t.name) LIKE LOWER(?) ESCAPE '!'", []any{"%" + escapeLike(query) + "%"}
	}

	total, _ := facades.Orm().Query().Table("teams t").Where(where, args...).Count()

	lastPage := int((total + teamsPerPage - 1) / teamsPerPage)
	if lastPage < 1 {
		lastPage = 1
	}
	page, _ := strconv.Atoi(ctx.Request().Query("page"))
	if page < 1 {
		page = 1
	}
	if page > lastPage {
		page = lastPage
	}

	return app.NewInertiaResponse(ctx, "admin/teams/index", inertia.Props{
		"teams": r.rows(where, args, teamsPerPage, (page-1)*teamsPerPage),
		"pagination": userPagination{
			Page:     page,
			PerPage:  teamsPerPage,
			Total:    total,
			LastPage: lastPage,
		},
		"filters": map[string]any{"q": query},
	})
}

// Show inspects one team: owner, members and projects, read-only (§6).
func (r *TeamController) Show(ctx http.Context) http.Response {
	team, ok := r.findTeam(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	ownerName := ""
	var owner models.User
	if err := facades.Orm().Query().Where("id", team.OwnerID).FirstOrFail(&owner); err == nil {
		ownerName = owner.Name
		if ownerName == "" {
			ownerName = owner.Email
		}
	}

	pending, _ := facades.Orm().Query().Model(&models.TeamInvitation{}).
		Where("team_id", team.ID).WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).Count()

	return app.NewInertiaResponse(ctx, "admin/teams/show", inertia.Props{
		"team": map[string]any{
			"id":             team.ID,
			"name":           team.Name,
			"ownerId":        team.OwnerID,
			"ownerName":      ownerName,
			"createdAt":      appsupport.FormatTime(team.CreatedAt, "Y-m-d H:i"),
			"pendingInvites": pending,
		},
		"members":  r.memberRows(team),
		"projects": r.projectRows(team),
	})
}

// rows queries the team list with member and project counts; limit 0 returns
// all rows (M7-1).
func (r *TeamController) rows(where string, args []any, limit, offset int) []teamRow {
	var found []struct {
		ID        uint
		Name      string
		OwnerID   uint
		OwnerName string
		Members   int64
		Projects  int64
		CreatedAt *carbon.DateTime
	}

	query := facades.Orm().Query().Table("teams t").
		Join("LEFT JOIN users u ON u.id = t.owner_id").
		Select("t.id", "t.name", "t.owner_id", "t.created_at",
			"COALESCE(NULLIF(u.name, ''), u.email, '') AS owner_name",
			"(SELECT count(*) FROM team_user tu WHERE tu.team_id = t.id) AS members",
			"(SELECT count(*) FROM projects p WHERE p.team_id = t.id) AS projects").
		Where(where, args...).OrderByDesc("t.id")
	if limit > 0 {
		query = query.Limit(limit).Offset(offset)
	}
	_ = query.Get(&found)

	rows := make([]teamRow, 0, len(found))
	for _, row := range found {
		rows = append(rows, teamRow{
			ID:        row.ID,
			Name:      row.Name,
			OwnerID:   row.OwnerID,
			OwnerName: row.OwnerName,
			Members:   row.Members,
			Projects:  row.Projects,
			CreatedAt: appsupport.FormatTime(row.CreatedAt, "Y-m-d H:i"),
		})
	}

	return rows
}

// memberRows lists the team's members with their roles (§6).
func (r *TeamController) memberRows(team *models.Team) []any {
	var found []struct {
		UserID uint
		Role   string
		Name   string
		Email  string
	}
	_ = facades.Orm().Query().Table("team_user tu").
		Join("JOIN users u ON u.id = tu.user_id").
		Select("tu.user_id", "tu.role", "u.name", "u.email").
		Where("tu.team_id = ?", team.ID).OrderBy("tu.id").Get(&found)

	rows := make([]any, 0, len(found))
	for _, row := range found {
		rows = append(rows, map[string]any{
			"userId": row.UserID, "role": row.Role, "name": row.Name, "email": row.Email,
		})
	}

	return rows
}

// projectRows lists the team's projects (§6).
func (r *TeamController) projectRows(team *models.Team) []any {
	var projects []models.Project
	_ = facades.Orm().Query().Where("team_id", team.ID).OrderByDesc("id").Get(&projects)

	rows := make([]any, 0, len(projects))
	for _, project := range projects {
		row := map[string]any{"id": project.ID, "name": project.Name, "description": ""}
		if project.Description != nil {
			row["description"] = *project.Description
		}
		rows = append(rows, row)
	}

	return rows
}

func (r *TeamController) findTeam(ctx http.Context) (*models.Team, bool) {
	id, _ := strconv.Atoi(ctx.Request().Route("team"))
	if id < 1 {
		return nil, false
	}

	var team models.Team
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&team); err != nil {
		return nil, false
	}

	return &team, true
}
