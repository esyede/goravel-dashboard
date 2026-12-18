package admin

import (
	"encoding/json"
	"time"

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
	data := r.aggregates()
	// Live parts: newest rows (cheap, by primary key) and the status strip.
	data.RecentSignups = r.recentSignups()
	data.RecentActivity = r.recentActivity(p)
	data.Maintenance = settings.Bool(ctx, "app.maintenance")
	data.SignupOpen = settings.Bool(ctx, "auth.signup_enabled")
	data.LogSize = services.NewLogFileService().TotalSize()
	data.Version = appsupport.AppVersion + " · Goravel " + support.Version
	data.LoginMailsRefused = services.MailRefusalsToday(services.LoginMail)
	data.SignupMailsRefused = services.MailRefusalsToday(services.SignupMail)
	if services.FeatureEnabled(ctx, services.FeatureAlerts) {
		for _, alert := range services.NewAdminAlertService().Recent() {
			data.Alerts = append(data.Alerts, views.DashboardAlert{
				Kind: alert.Kind, Count: int(alert.Count), Link: services.AlertLink(alert.Kind),
				At: appsupport.AdminStamp(alert.CreatedAt, "Y-m-d H:i"),
			})
		}
	}

	return views.Render(ctx, http.StatusOK, views.AdminDashboard(p, data))
}

// dashboardCacheKey holds the aggregate half of the dashboard (KPIs, charts,
// top teams) for dashboardCacheTTL: whole-table counts and daily series cost
// tens of milliseconds each on large tables and need not be second-accurate.
const (
	dashboardCacheKey = "admin.dashboard.aggregates"
	dashboardCacheTTL = 60 * time.Second
)

// aggregates returns the cached KPIs, series and top teams (JSON in the
// cache, so any cache store works).
func (r *DashboardController) aggregates() views.AdminDashboardData {
	raw, err := facades.Cache().Remember(dashboardCacheKey, dashboardCacheTTL, func() (any, error) {
		data := views.AdminDashboardData{
			Signups:        views.Series(appsupport.DailyCounts(appsupport.AppZone(), "users", "created_at", "", 30)),
			TeamSeries:     views.Series(appsupport.DailyCounts(appsupport.AppZone(), "teams", "created_at", "", 30)),
			SignInSeries:   views.Series(appsupport.DailyCounts(appsupport.AppZone(), "activity_logs", "created_at", "action = ? AND actor_type = ?", 30, "auth.login", "user")),
			ActivitySeries: views.Series(appsupport.DailyCounts(appsupport.AppZone(), "activity_logs", "created_at", "", 30)),
			TopTeams:       r.topTeams(),
		}
		r.stats(&data)
		encoded, err := json.Marshal(data)

		return string(encoded), err
	})

	var data views.AdminDashboardData
	if text, ok := raw.(string); err == nil && ok {
		_ = json.Unmarshal([]byte(text), &data)
	}

	return data
}

// topTeams ranks the 5 biggest teams by members (the owner included):
// count per team over the team_id index first, then fetch just 5 names.
func (r *DashboardController) topTeams() []views.TopTeam {
	var teams []views.TopTeam
	if err := facades.Orm().Query().Table("(SELECT team_id, count(*) AS members FROM team_user GROUP BY team_id ORDER BY members DESC, team_id LIMIT 5) c").
		Join("JOIN teams t ON t.id = c.team_id").
		Select("t.id", "t.name", "c.members").
		OrderByDesc("c.members").OrderBy("t.id").Get(&teams); err != nil {
		facades.Log().Error("admin dashboard top teams: " + err.Error())
	}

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
	if err := facades.Orm().Query().Table("users").
		Select("id", "name", "email", "created_at").
		OrderByDesc("id").Limit(5).Get(&users); err != nil {
		facades.Log().Error("admin dashboard signups: " + err.Error())
	}

	rows := make([]views.SignupRow, 0, len(users))
	for _, user := range users {
		rows = append(rows, views.SignupRow{ID: user.ID, Name: user.Name, Email: user.Email, At: appsupport.AdminStamp(user.CreatedAt, "Y-m-d H:i")})
	}

	return rows
}

// recentActivity lists the latest audit entries (M8-4), as many as fit
// beside the recent signups (views.AdminActivityRows).
func (r *DashboardController) recentActivity(p *views.Page) []views.ActivityEntry {
	var entries []struct {
		ID        uint
		Action    string
		ActorType string
		ActorName string
		CreatedAt *carbon.DateTime
	}
	if err := facades.Orm().Query().Table("activity_logs al").
		Join("LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id").
		Join("LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id").
		Select("al.id", "al.action", "al.actor_type", "al.created_at",
			"COALESCE(au.name, uu.name, '') AS actor_name").
		OrderByDesc("al.id").Limit(views.AdminActivityRows).Get(&entries); err != nil {
		facades.Log().Error("admin dashboard activity: " + err.Error())
	}

	rows := make([]views.ActivityEntry, 0, len(entries))
	for _, entry := range entries {
		actor := entry.ActorName
		if actor == "" {
			actor = p.T("admin.dashboard.someone")
			if entry.ActorType == "system" {
				actor = p.T("admin.dashboard.system")
			}
		}
		rows = append(rows, p.NewActivityEntry(actor, entry.Action, appsupport.AdminStamp(entry.CreatedAt, "Y-m-d H:i")).By(entry.ActorType))
	}

	return rows
}

// stats fills the KPI values. "New users" counts the 30 calendar days
// including today; the delta compares against the 30 days before that and
// stays nil when that period is empty.
func (r *DashboardController) stats(data *views.AdminDashboardData) {
	// Window bounds are display-timezone days, like the chart buckets, bound
	// as UTC times: the KPI and the chart never disagree.
	today := appsupport.InZone(appsupport.AppZone(), nil).StartOfDay()
	current := appsupport.StoredTime(today.Copy().SubDays(29))
	previous := appsupport.StoredTime(today.Copy().SubDays(59))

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
