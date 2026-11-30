package admin

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	appsupport "goravel/app/support"
	"goravel/app/views"
)

const teamsPerPage = 25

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
	// LastActivity is the newest audit entry of the team ("" if none).
	LastActivity string `json:"lastActivity"`
	// Pending counts open (unaccepted, unexpired) invitations.
	Pending int64 `json:"pending"`
}

// Index renders the searchable team list (§6).
func (r *TeamController) Index(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))

	days := appsupport.DayRangeFrom(ctx)
	projects := ctx.Request().Query("projects")
	if projects != "none" && projects != "some" {
		projects = ""
	}
	size := ctx.Request().Query("members")
	if size != "solo" && size != "many" {
		size = ""
	}
	clauses, args := []string{"1 = 1"}, []any{}
	if query != "" {
		// Team name, or the owner's name or email.
		like := "%" + escapeLike(query) + "%"
		clauses = append(clauses, "(LOWER(t.name) LIKE LOWER(?) ESCAPE '!' OR EXISTS (SELECT 1 FROM users o WHERE o.id = t.owner_id AND (LOWER(o.name) LIKE LOWER(?) ESCAPE '!' OR LOWER(o.email) LIKE LOWER(?) ESCAPE '!')))")
		args = append(args, like, like, like)
	}
	switch projects {
	case "none":
		clauses = append(clauses, "NOT EXISTS (SELECT 1 FROM projects pr WHERE pr.team_id = t.id)")
	case "some":
		clauses = append(clauses, "EXISTS (SELECT 1 FROM projects pr WHERE pr.team_id = t.id)")
	}
	switch size {
	case "solo":
		clauses = append(clauses, "(SELECT count(*) FROM team_user tu WHERE tu.team_id = t.id) <= 1")
	case "many":
		clauses = append(clauses, "(SELECT count(*) FROM team_user tu WHERE tu.team_id = t.id) > 1")
	}
	dayClauses, dayArgs := days.Clauses("t.created_at")
	clauses = append(clauses, dayClauses...)
	args = append(args, dayArgs...)
	where := strings.Join(clauses, " AND ")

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

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.teams.title")
	p.Subtitle = p.T("admin.teams.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	data := views.TeamsIndexData{
		Query:    query,
		From:     days.From,
		To:       days.To,
		Projects: projects,
		Members:  size,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/teams", Query: url.Values{
			"q": {query}, "from": {days.From}, "to": {days.To}, "projects": {projects}, "members": {size},
		}},
	}
	for _, row := range r.rows(where, args, teamsPerPage, (page-1)*teamsPerPage) {
		data.Rows = append(data.Rows, views.TeamListRow(row))
	}

	return views.Render(ctx, http.StatusOK, views.AdminTeamsIndex(p, data))
}

// teamOptionsLimit caps one page of remote team-select results.
const teamOptionsLimit = 20

// Options answers the remote team selects of the filter bars: up to 20
// teams whose name contains ?q=, by name. JSON {items: [{value, label}],
// more: bool} — the page never renders the whole team list.
func (r *TeamController) Options(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))
	builder := facades.Orm().Query().Table("teams").Select("id", "name")
	if query != "" {
		builder = builder.Where("LOWER(name) LIKE LOWER(?) ESCAPE '!'", "%"+escapeLike(query)+"%")
	}

	var teams []struct {
		ID   uint
		Name string
	}
	_ = builder.OrderBy("name").OrderBy("id").Limit(teamOptionsLimit + 1).Get(&teams)

	more := len(teams) > teamOptionsLimit
	if more {
		teams = teams[:teamOptionsLimit]
	}
	items := make([]map[string]string, 0, len(teams))
	for _, team := range teams {
		items = append(items, map[string]string{"value": strconv.FormatUint(uint64(team.ID), 10), "label": team.Name})
	}

	return ctx.Response().Header("Cache-Control", "no-store").Json(http.StatusOK, map[string]any{"items": items, "more": more})
}

// Show inspects one team: owner, members and projects, read-only (§6).
func (r *TeamController) Show(ctx http.Context) http.Response {
	team, ok := r.findTeam(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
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

	p := views.NewAdminPage(ctx)
	p.Title = team.Name
	p.Subtitle = p.Tf("admin.teams.show_subtitle", map[string]string{"owner": ownerName})
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("admin.teams.title"), Href: "/admin/teams"},
		{Label: team.Name},
	}

	return views.Render(ctx, http.StatusOK, views.AdminTeamShow(p, views.TeamShowData{
		Team: views.TeamDetail{
			ID: team.ID, Name: team.Name, OwnerID: team.OwnerID, OwnerName: ownerName,
			CreatedAt: appsupport.FormatTime(team.CreatedAt, "Y-m-d H:i"), PendingInvites: pending,
		},
		Members:  r.memberRows(team),
		Projects: r.projectRows(team),
	}))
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
	r.attachLastActivity(rows)

	return rows
}

// attachLastActivity fills each row's newest audit entry time and open
// invitation count (one query each).
func (r *TeamController) attachLastActivity(rows []teamRow) {
	ids := make([]any, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return
	}

	var found []struct {
		TeamID uint
		Last   *carbon.DateTime
	}
	_ = facades.Orm().Query().Table("activity_logs").
		Select("team_id", "MAX(created_at) AS last").
		WhereIn("team_id", ids).Group("team_id").Get(&found)

	last := map[uint]string{}
	for _, row := range found {
		last[row.TeamID] = appsupport.FormatTime(row.Last, "Y-m-d H:i")
	}
	for i := range rows {
		rows[i].LastActivity = last[rows[i].ID]
	}

	var pending []struct {
		TeamID uint
		Open   int64
	}
	_ = facades.Orm().Query().Table("team_invitations").
		Select("team_id", "count(*) AS open").
		WhereIn("team_id", ids).WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Group("team_id").Get(&pending)
	open := map[uint]int64{}
	for _, row := range pending {
		open[row.TeamID] = row.Open
	}
	for i := range rows {
		rows[i].Pending = open[rows[i].ID]
	}
}

// memberRows lists the team's members with their roles (§6).
func (r *TeamController) memberRows(team *models.Team) []views.TeamMemberRow {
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

	rows := make([]views.TeamMemberRow, 0, len(found))
	for _, row := range found {
		role := row.Role
		if row.UserID == team.OwnerID {
			role = "owner"
		}
		rows = append(rows, views.TeamMemberRow{UserID: row.UserID, Role: role, Name: row.Name, Email: row.Email})
	}

	return rows
}

// projectRows lists the team's projects (§6).
func (r *TeamController) projectRows(team *models.Team) []views.ProjectRow {
	var projects []models.Project
	_ = facades.Orm().Query().Where("team_id", team.ID).OrderByDesc("id").Get(&projects)

	rows := make([]views.ProjectRow, 0, len(projects))
	for _, project := range projects {
		row := views.ProjectRow{ID: project.ID, Name: project.Name}
		if project.Description != nil {
			row.Description = *project.Description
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
