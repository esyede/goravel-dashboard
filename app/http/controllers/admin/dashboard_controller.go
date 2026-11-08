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
		"signups":        r.signups(),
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

// recentSignups lists the 5 newest accounts (M8-4).
func (r *DashboardController) recentSignups() []any {
	var users []struct {
		ID        uint
		Name      string
		Email     string
		CreatedAt string
	}
	_ = facades.Orm().Query().Raw(`SELECT id, name, email,
		to_char(created_at, 'YYYY-MM-DD HH24:MI') AS created_at
	FROM users ORDER BY id DESC LIMIT 5`).Get(&users)

	rows := make([]any, 0, len(users))
	for _, user := range users {
		rows = append(rows, map[string]any{
			"id": user.ID, "name": user.Name, "email": user.Email, "createdAt": user.CreatedAt,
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
		CreatedAt string
	}
	_ = facades.Orm().Query().Raw(`SELECT al.id, al.action, al.actor_type,
		to_char(al.created_at, 'YYYY-MM-DD HH24:MI') AS created_at,
		COALESCE(au.name, uu.name, '') AS actor_name
	FROM activity_logs al
	LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id
	LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id
	ORDER BY al.id DESC LIMIT 10`).Get(&entries)

	rows := make([]any, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, map[string]any{
			"id": entry.ID, "action": entry.Action, "actorType": entry.ActorType,
			"actorName": entry.ActorName, "createdAt": entry.CreatedAt,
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
	_ = facades.Orm().Query().Raw(`SELECT
		count(*) AS total,
		count(*) FILTER (WHERE created_at >= CURRENT_DATE - interval '29 days') AS new30,
		count(*) FILTER (WHERE created_at >= CURRENT_DATE - interval '59 days' AND created_at < CURRENT_DATE - interval '29 days') AS prev30,
		count(*) FILTER (WHERE suspended_at IS NOT NULL) AS suspended
	FROM users`).FirstOrFail(&row)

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

// signupBucket is one day of the signup chart (M6-3).
type signupBucket struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}

// signups returns one bucket per day for the last 30 days (single GROUP BY query, M6-3).
func (r *DashboardController) signups() []signupBucket {
	var rows []struct {
		Day   string
		Count int64
	}
	_ = facades.Orm().Query().Raw(`SELECT to_char(created_at, 'YYYY-MM-DD') AS day, count(*) AS count
	FROM users
	WHERE created_at >= CURRENT_DATE - interval '29 days'
	GROUP BY 1 ORDER BY 1`).Get(&rows)

	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Day] = row.Count
	}

	buckets := make([]signupBucket, 0, 30)
	for i := 29; i >= 0; i-- {
		// carbon follows app.timezone, matching the DB session timezone (§9).
		day := carbon.Now().SubDays(i).ToDateString()
		buckets = append(buckets, signupBucket{Day: day, Count: counts[day]})
	}

	return buckets
}
