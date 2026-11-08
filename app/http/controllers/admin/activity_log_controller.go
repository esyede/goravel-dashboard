package admin

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
)

const activityPerPage = 50

type ActivityLogController struct {
}

func NewActivityLogController() *ActivityLogController {
	return &ActivityLogController{}
}

// activityFilters are the composable list filters (M8-2).
type activityFilters struct {
	Action    string
	ActorType string
	From      string
	To        string
}

type activityRow struct {
	ID          uint   `json:"id"`
	CreatedAt   string `json:"createdAt"`
	ActorType   string `json:"actorType"`
	ActorName   string `json:"actorName"`
	Action      string `json:"action"`
	SubjectType string `json:"subjectType"`
	SubjectID   uint64 `json:"subjectId"`
	TeamName    string `json:"teamName"`
	IP          string `json:"ip"`
	UserAgent   string `json:"userAgent"`
	Properties  string `json:"properties"`
}

type activityPagination struct {
	Page     int   `json:"page"`
	PerPage  int   `json:"perPage"`
	Total    int64 `json:"total"`
	LastPage int   `json:"lastPage"`
}

type activityFilterProps struct {
	Action    string `json:"action"`
	ActorType string `json:"actorType"`
	From      string `json:"from"`
	To        string `json:"to"`
}

// Index renders the audit trail with composable filters (§6, M8-2).
func (r *ActivityLogController) Index(ctx http.Context) http.Response {
	filters := r.filters(ctx)
	where, args := filters.where()

	var count struct {
		Count int64
	}
	_ = facades.Orm().Query().Raw("SELECT count(*) AS count FROM activity_logs al WHERE "+where, args...).FirstOrFail(&count)

	lastPage := int((count.Count + activityPerPage - 1) / activityPerPage)
	if lastPage < 1 {
		lastPage = 1
	}
	page := r.page(ctx)
	if page > lastPage {
		page = lastPage
	}

	return app.NewInertiaResponse(ctx, "admin/activity-logs/index", inertia.Props{
		"entries":    r.rows(where, args, activityPerPage, (page-1)*activityPerPage),
		"pagination": activityPagination{Page: page, PerPage: activityPerPage, Total: count.Count, LastPage: lastPage},
		"filters":    activityFilterProps{Action: filters.Action, ActorType: filters.ActorType, From: filters.From, To: filters.To},
		"actions":    r.actions(),
	})
}

// rows queries one page of activity entries with actor/team display names (M8-2).
func (r *ActivityLogController) rows(where string, args []any, limit, offset int) []activityRow {
	query := `SELECT al.id,
		to_char(al.created_at, 'YYYY-MM-DD HH24:MI') AS created_at,
		al.actor_type, al.action,
		COALESCE(al.subject_type, '') AS subject_type, COALESCE(al.subject_id, 0) AS subject_id,
		COALESCE(al.ip, '') AS ip, COALESCE(al.user_agent, '') AS user_agent,
		COALESCE(al.properties::text, '') AS properties,
		COALESCE(au.name, uu.name, '') AS actor_name,
		COALESCE(t.name, '') AS team_name
	FROM activity_logs al
	LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id
	LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id
	LEFT JOIN teams t ON t.id = al.team_id
	WHERE ` + where + ` ORDER BY al.id DESC LIMIT ` + strconv.Itoa(limit) + ` OFFSET ` + strconv.Itoa(offset)

	var found []struct {
		ID          uint
		CreatedAt   string
		ActorType   string
		Action      string
		SubjectType string
		SubjectID   uint64
		IP          string
		UserAgent   string
		Properties  string
		ActorName   string
		TeamName    string
	}
	_ = facades.Orm().Query().Raw(query, args...).Get(&found)

	rows := make([]activityRow, 0, len(found))
	for _, row := range found {
		rows = append(rows, activityRow{
			ID: row.ID, CreatedAt: row.CreatedAt, ActorType: row.ActorType,
			ActorName: row.ActorName, Action: row.Action,
			SubjectType: row.SubjectType, SubjectID: row.SubjectID,
			TeamName: row.TeamName, IP: row.IP, UserAgent: row.UserAgent,
			Properties: row.Properties,
		})
	}

	return rows
}

// actions lists the distinct action values for the filter select (M8-2).
func (r *ActivityLogController) actions() []string {
	var rows []struct {
		Action string
	}
	_ = facades.Orm().Query().Raw("SELECT DISTINCT action FROM activity_logs ORDER BY action").Get(&rows)

	actions := make([]string, 0, len(rows))
	for _, row := range rows {
		actions = append(actions, row.Action)
	}

	return actions
}

func (r *ActivityLogController) filters(ctx http.Context) activityFilters {
	actorType := ctx.Request().Query("actorType")
	if actorType != "user" && actorType != "admin" && actorType != "system" {
		actorType = "all"
	}

	return activityFilters{
		Action:    strings.TrimSpace(ctx.Request().Query("action")),
		ActorType: actorType,
		From:      validDay(ctx.Request().Query("from")),
		To:        validDay(ctx.Request().Query("to")),
	}
}

func (r *ActivityLogController) page(ctx http.Context) int {
	page, _ := strconv.Atoi(ctx.Request().Query("page"))
	if page < 1 {
		page = 1
	}

	return page
}

// where builds the composable filter clause; date bounds use UTC days (§9).
func (r activityFilters) where() (string, []any) {
	clauses := []string{"1 = 1"}
	args := []any{}

	if r.Action != "" {
		clauses = append(clauses, "al.action = ?")
		args = append(args, r.Action)
	}

	switch r.ActorType {
	case "user", "admin", "system":
		clauses = append(clauses, "al.actor_type = ?")
		args = append(args, r.ActorType)
	}

	if r.From != "" {
		clauses = append(clauses, "al.created_at >= ?")
		args = append(args, r.From+" 00:00:00")
	}
	if r.To != "" {
		clauses = append(clauses, "al.created_at <= ?")
		args = append(args, r.To+" 23:59:59")
	}

	return strings.Join(clauses, " AND "), args
}

// validDay accepts YYYY-MM-DD only, empty otherwise (M8-2).
func validDay(value string) string {
	if len(value) == 10 && carbon.Parse(value).IsValid() && carbon.Parse(value).ToDateString() == value {
		return value
	}

	return ""
}
