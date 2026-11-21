package admin

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support"
	"github.com/goravel/framework/support/carbon"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	appsupport "goravel/app/support"
)

type DashboardController struct {
}

func NewDashboardController() *DashboardController {
	return &DashboardController{}
}

// Index renders the admin dashboard with KPI cards and the signup chart (§6, M6-3).
func (r *DashboardController) Index(ctx http.Context) http.Response {
	return app.NewInertiaResponse(ctx, "admin/dashboard", inertia.Props{
		"stats":          r.stats(),
		"signups":        appsupport.DailyCounts("users", "created_at", "", 30),
		"trends":         r.trends(),
		"topTeams":       r.topTeams(),
		"recentSignups":  r.recentSignups(),
		"recentActivity": r.recentActivity(),
		"status":         r.status(ctx),
	})
}

// status feeds the system status strip (M9-2).
func (r *DashboardController) status(ctx http.Context) map[string]any {
	settings := services.NewSettingsService()

	return map[string]any{
		"maintenance": settings.Bool(ctx, "app.maintenance"),
		"signup":      settings.Bool(ctx, "auth.signup_enabled"),
		"logSize":     services.NewLogFileService().TotalSize(),
		"version":     support.Version,
	}
}

// trends feeds the KPI sparklines: plain daily counts aligned with the
// signups chart days (kept as bare numbers so `signups` stays the only
// {day,count} series on the page).
func (r *DashboardController) trends() map[string][]int64 {
	counts := func(series []appsupport.DayCount) []int64 {
		out := make([]int64, len(series))
		for i, bucket := range series {
			out[i] = bucket.Count
		}

		return out
	}

	return map[string][]int64{
		"teams":    counts(appsupport.DailyCounts("teams", "created_at", "", 30)),
		"projects": counts(appsupport.DailyCounts("projects", "created_at", "", 30)),
		"activity": counts(appsupport.DailyCounts("activity_logs", "created_at", "", 30)),
	}
}

// topTeams ranks the 5 biggest teams by projects, then members.
func (r *DashboardController) topTeams() []any {
	var teams []struct {
		ID       uint
		Name     string
		Members  int64
		Projects int64
	}
	_ = facades.Orm().Query().Table("teams t").
		Select("t.id", "t.name",
			"(SELECT count(*) FROM team_user tu WHERE tu.team_id = t.id) AS members",
			"(SELECT count(*) FROM projects p WHERE p.team_id = t.id) AS projects").
		OrderByDesc("projects").OrderByDesc("members").OrderBy("t.id").
		Limit(5).Get(&teams)

	rows := make([]any, 0, len(teams))
	for _, team := range teams {
		rows = append(rows, map[string]any{
			"id": team.ID, "name": team.Name, "members": team.Members, "projects": team.Projects,
		})
	}

	return rows
}

// recentSignups lists the 5 newest accounts (M8-4).
func (r *DashboardController) recentSignups() []any {
	var users []struct {
		ID        uint
		Name      string
		Email     string
		CreatedAt *carbon.DateTime
	}
	_ = facades.Orm().Query().Table("users").
		Select("id", "name", "email", "created_at").
		OrderByDesc("id").Limit(5).Get(&users)

	rows := make([]any, 0, len(users))
	for _, user := range users {
		rows = append(rows, map[string]any{
			"id": user.ID, "name": user.Name, "email": user.Email,
			"createdAt": appsupport.FormatTime(user.CreatedAt, "Y-m-d H:i"),
		})
	}

	return rows
}

// recentActivity lists the 10 latest audit entries (M8-4).
func (r *DashboardController) recentActivity() []any {
	var entries []struct {
		ID        uint
		Action    string
		ActorType string
		ActorName string
		CreatedAt *carbon.DateTime
	}
	_ = facades.Orm().Query().Table("activity_logs al").
		Join("LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id").
		Join("LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id").
		Select("al.id", "al.action", "al.actor_type", "al.created_at",
			"COALESCE(au.name, uu.name, '') AS actor_name").
		OrderByDesc("al.id").Limit(10).Get(&entries)

	rows := make([]any, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, map[string]any{
			"id": entry.ID, "action": entry.Action, "actorType": entry.ActorType,
			"actorName": entry.ActorName,
			"createdAt": appsupport.FormatTime(entry.CreatedAt, "Y-m-d H:i"),
		})
	}

	return rows
}

// stats aggregates the KPI card values in one pass (M6-3).
// "New users" counts the 30 calendar days including today; the delta compares
// against the 30 days before that and is null when that period is empty.
func (r *DashboardController) stats() map[string]any {
	var row struct {
		Total     int64
		New30     int64
		Prev30    int64
		Suspended int64
	}
	// Window bounds come from carbon (app.timezone), like the chart buckets,
	// so the KPI and the chart never disagree because of the DB session timezone.
	current := carbon.NewDateTime(carbon.Now().SubDays(29).StartOfDay())
	previous := carbon.NewDateTime(carbon.Now().SubDays(59).StartOfDay())
	row.Total, _ = facades.Orm().Query().Table("users").Count()
	row.New30, _ = facades.Orm().Query().Table("users").Where("created_at >= ?", current).Count()
	row.Prev30, _ = facades.Orm().Query().Table("users").
		Where("created_at >= ? AND created_at < ?", previous, current).Count()
	row.Suspended, _ = facades.Orm().Query().Table("users").Where("suspended_at IS NOT NULL").Count()

	var delta any
	if row.Prev30 > 0 {
		delta = (row.New30 - row.Prev30) * 100 / row.Prev30
	}

	teams, _ := facades.Orm().Query().Model(&models.Team{}).Count()
	projects, _ := facades.Orm().Query().Model(&models.Project{}).Count()

	return map[string]any{
		"totalUsers":     row.Total,
		"newUsers":       row.New30,
		"newUsersDelta":  delta,
		"totalTeams":     teams,
		"totalProjects":  projects,
		"suspendedUsers": row.Suspended,
	}
}
