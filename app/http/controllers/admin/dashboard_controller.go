package admin

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	appsupport "goravel/app/support"
	"goravel/app/views"
)

type DashboardController struct {
}

func NewDashboardController() *DashboardController {
	return &DashboardController{}
}

// Index renders the admin dashboard: KPI cards, signup chart, system status,
// top teams, recent signups and activity (§6, M6-3, M8-4, M9-2).
func (r *DashboardController) Index(ctx http.Context) http.Response {
	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.dashboard.title")
	p.Subtitle = p.Tf("admin.dashboard.welcome", map[string]string{"name": p.DisplayName()})
	p.Crumbs = []views.Crumb{{Label: p.Title}}

	settings := services.NewSettingsService()
	data := views.AdminDashboardData{
		Signups:        views.Series(appsupport.DailyCounts("users", "created_at", "", 30)),
		TeamSeries:     views.Series(appsupport.DailyCounts("teams", "created_at", "", 30)),
		SignInSeries:   views.Series(appsupport.DailyCounts("activity_logs", "created_at", "action = ? AND actor_type = ?", 30, "auth.login", "user")),
		ActivitySeries: views.Series(appsupport.DailyCounts("activity_logs", "created_at", "", 30)),
		TopTeams:       r.topTeams(),
		RecentSignups:  r.recentSignups(),
		RecentActivity: r.recentActivity(p),
		Maintenance:    settings.Bool(ctx, "app.maintenance"),
		SignupOpen:     settings.Bool(ctx, "auth.signup_enabled"),
		LogSize:        services.NewLogFileService().TotalSize(),
		Version:        support.Version,
	}
	r.stats(&data)

	return views.Render(ctx, http.StatusOK, views.AdminDashboard(p, data))
}

// topTeams ranks the 5 biggest teams by members (the owner included).
func (r *DashboardController) topTeams() []views.TopTeam {
	var teams []views.TopTeam
	_ = facades.Orm().Query().Table("teams t").
		Select("t.id", "t.name",
			"(SELECT count(*) FROM team_user tu WHERE tu.team_id = t.id) AS members").
		OrderByDesc("members").OrderBy("t.id").
		Limit(5).Get(&teams)

	return teams
}

// recentSignups lists the 5 newest accounts (M8-4).
func (r *DashboardController) recentSignups() []views.SignupRow {
	var users []struct {
		ID        uint
		Name      string
		Email     string
		CreatedAt *carbon.DateTime
	}
	_ = facades.Orm().Query().Table("users").
		Select("id", "name", "email", "created_at").
		OrderByDesc("id").Limit(5).Get(&users)

	rows := make([]views.SignupRow, 0, len(users))
	for _, user := range users {
		rows = append(rows, views.SignupRow{ID: user.ID, Name: user.Name, Email: user.Email, At: appsupport.FormatTime(user.CreatedAt, "Y-m-d H:i")})
	}

	return rows
}

// recentActivity lists the 10 latest audit entries (M8-4).
func (r *DashboardController) recentActivity(p *views.Page) []views.ActivityEntry {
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

	rows := make([]views.ActivityEntry, 0, len(entries))
	for _, entry := range entries {
		actor := entry.ActorName
		if actor == "" {
			actor = p.T("admin.dashboard.someone")
			if entry.ActorType == "system" {
				actor = p.T("admin.dashboard.system")
			}
		}
		rows = append(rows, p.NewActivityEntry(actor, entry.Action, appsupport.FormatTime(entry.CreatedAt, "Y-m-d H:i")))
	}

	return rows
}

// stats fills the KPI values. "New users" counts the 30 calendar days
// including today; the delta compares against the 30 days before that and
// stays nil when that period is empty.
func (r *DashboardController) stats(data *views.AdminDashboardData) {
	// Window bounds come from carbon (app.timezone), like the chart buckets,
	// so the KPI and the chart never disagree because of the DB session timezone.
	current := carbon.NewDateTime(carbon.Now().SubDays(29).StartOfDay())
	previous := carbon.NewDateTime(carbon.Now().SubDays(59).StartOfDay())

	data.TotalUsers, _ = facades.Orm().Query().Table("users").Count()
	data.NewUsers, _ = facades.Orm().Query().Table("users").Where("created_at >= ?", current).Count()
	prev30, _ := facades.Orm().Query().Table("users").
		Where("created_at >= ? AND created_at < ?", previous, current).Count()
	data.Suspended, _ = facades.Orm().Query().Table("users").Where("suspended_at IS NOT NULL").Count()

	if prev30 > 0 {
		delta := (data.NewUsers - prev30) * 100 / prev30
		data.NewUsersDelta = &delta
	}

	data.TotalTeams, _ = facades.Orm().Query().Model(&models.Team{}).Count()
	// Active users: signed in within the same 30-day window.
	data.ActiveUsers, _ = facades.Orm().Query().Table("users").Where("last_login_at >= ?", current).Count()
}
