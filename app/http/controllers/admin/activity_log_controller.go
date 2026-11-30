package admin

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/support"
	"goravel/app/views"
)

const activityPerPage = 50

// activityQuery joins the display names the list shows and searches.
func activityQuery() orm.Query {
	return facades.Orm().Query().Table("activity_logs al").
		Join("LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id").
		Join("LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id").
		Join("LEFT JOIN teams t ON t.id = al.team_id")
}

var activityCategoryPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

type ActivityLogController struct {
}

func NewActivityLogController() *ActivityLogController {
	return &ActivityLogController{}
}

// activityFilters are the composable list filters (M8-2).
type activityFilters struct {
	Action    string
	ActorType string
	Category  string
	Query     string
	From      string
	To        string
}

type activityRow struct {
	ID          uint   `json:"id"`
	CreatedAt   string `json:"createdAt"`
	ActorType   string `json:"actorType"`
	ActorID     uint64 `json:"actorId"`
	ActorName   string `json:"actorName"`
	Action      string `json:"action"`
	SubjectType string `json:"subjectType"`
	SubjectID   uint64 `json:"subjectId"`
	TeamName    string `json:"teamName"`
	IP          string `json:"ip"`
	UserAgent   string `json:"userAgent"`
	Properties  string `json:"properties"`
}

type activityCategory struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// activityFacets feed the viewer's sidebar; each is counted with every
// other filter applied, so the numbers match what a click would show.
type activityFacets struct {
	Actors     map[string]int64   `json:"actors"`
	Categories []activityCategory `json:"categories"`
}

// Index renders the audit trail with composable filters (§6, M8-2).
func (r *ActivityLogController) Index(ctx http.Context) http.Response {
	filters := r.filters(ctx)
	where, args := filters.where()
	perPage := r.perPage(ctx)

	total, _ := activityQuery().Where(where, args...).Count()

	lastPage := int((total + int64(perPage) - 1) / int64(perPage))
	if lastPage < 1 {
		lastPage = 1
	}
	page := r.page(ctx)
	if page > lastPage {
		page = lastPage
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.activity.title")
	p.Subtitle = p.T("admin.activity.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	viewFilters := views.ActivityFilters{
		Action: filters.Action, ActorType: filters.ActorType, Category: filters.Category,
		Query: filters.Query, From: filters.From, To: filters.To, PerPage: perPage,
	}
	facets := r.facets(filters)
	data := views.ActivityIndexData{
		Filters: viewFilters,
		Actions: r.actions(),
		Actors:  facets.Actors,
		Pager:   views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/activity-logs", Query: viewFilters.Values()},
	}
	for _, category := range facets.Categories {
		data.Categories = append(data.Categories, views.FacetCount{Name: category.Name, Count: category.Count})
	}
	for _, row := range r.rows(where, args, perPage, (page-1)*perPage) {
		data.Rows = append(data.Rows, views.ActivityLogRow(row))
	}

	return views.Render(ctx, http.StatusOK, views.AdminActivity(p, data))
}

// facets counts entries per actor type and per action category.
func (r *ActivityLogController) facets(filters activityFilters) activityFacets {
	facets := activityFacets{Actors: map[string]int64{"user": 0, "admin": 0, "system": 0}, Categories: []activityCategory{}}

	withoutActor := filters
	withoutActor.ActorType = "all"
	where, args := withoutActor.where()
	var actors []struct {
		ActorType string
		Count     int64
	}
	_ = activityQuery().Select("al.actor_type", "count(*) AS count").
		Where(where, args...).Group("al.actor_type").Get(&actors)
	for _, row := range actors {
		facets.Actors[row.ActorType] = row.Count
	}

	withoutCategory := filters
	withoutCategory.Category = ""
	withoutCategory.Action = ""
	where, args = withoutCategory.where()
	var actions []struct {
		Action string
		Count  int64
	}
	_ = activityQuery().Select("al.action", "count(*) AS count").
		Where(where, args...).Group("al.action").Get(&actions)

	// Aggregate the <category>.<event> names into their category prefix in Go;
	// the split is not expressible in portable SQL.
	counts := map[string]int64{}
	for _, row := range actions {
		category, _, _ := strings.Cut(row.Action, ".")
		counts[category] += row.Count
	}
	for name, count := range counts {
		facets.Categories = append(facets.Categories, activityCategory{Name: name, Count: count})
	}
	sort.Slice(facets.Categories, func(i, j int) bool {
		if facets.Categories[i].Count != facets.Categories[j].Count {
			return facets.Categories[i].Count > facets.Categories[j].Count
		}
		return facets.Categories[i].Name < facets.Categories[j].Name
	})

	return facets
}

// rows queries one page of activity entries with actor/team display names (M8-2).
func (r *ActivityLogController) rows(where string, args []any, limit, offset int) []activityRow {
	var found []struct {
		ID          uint
		CreatedAt   *carbon.DateTime
		ActorType   string
		ActorID     uint64
		Action      string
		SubjectType string
		SubjectID   uint64
		IP          string
		UserAgent   string
		Properties  string
		ActorName   string
		TeamName    string
	}
	_ = activityQuery().
		Select("al.id", "al.created_at", "al.actor_type", "al.action",
			"COALESCE(al.actor_id, 0) AS actor_id",
			"COALESCE(al.subject_type, '') AS subject_type", "COALESCE(al.subject_id, 0) AS subject_id",
			"COALESCE(al.ip, '') AS ip", "COALESCE(al.user_agent, '') AS user_agent",
			"COALESCE("+support.AsText("al.properties")+", '') AS properties",
			"COALESCE(au.name, uu.name, '') AS actor_name",
			"COALESCE(t.name, '') AS team_name").
		Where(where, args...).OrderByDesc("al.id").Limit(limit).Offset(offset).Get(&found)

	rows := make([]activityRow, 0, len(found))
	for _, row := range found {
		rows = append(rows, activityRow{
			ID: row.ID, CreatedAt: support.FormatTime(row.CreatedAt, "Y-m-d H:i:s"), ActorType: row.ActorType,
			ActorID:   row.ActorID,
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
	_ = facades.Orm().Query().Table("activity_logs").Distinct("action").OrderBy("action").Get(&rows)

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

	category := ctx.Request().Query("category")
	if !activityCategoryPattern.MatchString(category) {
		category = ""
	}

	return activityFilters{
		Action:    strings.TrimSpace(ctx.Request().Query("action")),
		ActorType: actorType,
		Category:  category,
		Query:     strings.TrimSpace(ctx.Request().Query("q")),
		From:      validDay(ctx.Request().Query("from")),
		To:        validDay(ctx.Request().Query("to")),
	}
}

// perPage accepts 25, 50 or 100 entries per page (default 50).
func (r *ActivityLogController) perPage(ctx http.Context) int {
	perPage, _ := strconv.Atoi(ctx.Request().Query("per_page"))
	if perPage != 25 && perPage != 100 {
		return activityPerPage
	}

	return perPage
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

	if r.Category != "" {
		// The category is the <category>.<event> prefix; matching it here avoids
		// a per-driver string split function in SQL.
		clauses = append(clauses, "(al.action = ? OR al.action LIKE ? ESCAPE '!')")
		args = append(args, r.Category, escapeLike(r.Category)+".%")
	}

	if r.Query != "" {
		// Case-insensitive literal match: escape LIKE wildcards in the user's text.
		like := "%" + escapeLike(r.Query) + "%"
		clauses = append(clauses, "(LOWER(al.action) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE(au.name, uu.name, '')) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE(t.name, '')) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE("+support.AsText("al.properties")+", '')) LIKE LOWER(?) ESCAPE '!')")
		args = append(args, like, like, like, like)
	}

	switch r.ActorType {
	case "user", "admin", "system":
		clauses = append(clauses, "al.actor_type = ?")
		args = append(args, r.ActorType)
	}

	if r.From != "" {
		// Bind times, not strings: SQLite stores RFC3339 text ("…T…Z"), which
		// never compares right against "YYYY-MM-DD HH:MM:SS".
		clauses = append(clauses, "al.created_at >= ?")
		args = append(args, carbon.NewDateTime(carbon.Parse(r.From).StartOfDay()))
	}
	if r.To != "" {
		clauses = append(clauses, "al.created_at < ?")
		args = append(args, carbon.NewDateTime(carbon.Parse(r.To).AddDay().StartOfDay()))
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
