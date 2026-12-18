package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// activityQuery joins the display names the list shows and searches.
func activityQuery() orm.Query {
	return facades.Orm().Query().Table("activity_logs al").
		Join("LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id").
		Join("LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id").
		Join("LEFT JOIN teams t ON t.id = al.team_id")
}

var activityCategoryPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// searchWindowDays bounds a text search that names no dates.
const searchWindowDays = 30

type ActivityLogController struct {
}

func NewActivityLogController() *ActivityLogController {
	return &ActivityLogController{}
}

// query is the base of the count and facet queries: the actor/team joins
// only matter to the free-text search (names), so without one they are
// left out (a count over the bare table is a cheap index scan).
func (r activityFilters) query() orm.Query {
	if r.Query != "" {
		return activityQuery()
	}

	return facades.Orm().Query().Table("activity_logs al")
}

// activityFilters are the composable list filters (M8-2).
type activityFilters struct {
	Action    string
	ActorType string
	Category  string
	Query     string
	From      string
	To        string
	TeamID    uint // entries of this team
	UserID    uint // entries by this member (actor_type user)
}

type activityRow struct {
	ID          uint          `json:"id"`
	CreatedAt   support.Stamp `json:"createdAt"`
	ActorType   string        `json:"actorType"`
	ActorID     uint64        `json:"actorId"`
	ActorName   string        `json:"actorName"`
	Action      string        `json:"action"`
	SubjectType string        `json:"subjectType"`
	SubjectID   uint64        `json:"subjectId"`
	TeamID      uint64        `json:"teamId"`
	TeamName    string        `json:"teamName"`
	IP          string        `json:"ip"`
	UserAgent   string        `json:"userAgent"`
	Properties  string        `json:"properties"`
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
	total, err := r.total(filters, where, args)
	if err != nil {
		return views.RenderFailure(ctx, "count activity", err)
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.activity.title")
	p.Subtitle = p.T("admin.activity.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.logs_group"), Href: "/admin/activity-logs"}, {Label: p.Title}}

	viewFilters := views.ActivityFilters{
		Action: filters.Action, ActorType: filters.ActorType, Category: filters.Category,
		Query: filters.Query, From: filters.From, To: filters.To, PerPage: perPage,
		Team: filters.TeamID, User: filters.UserID,
	}
	if filters.UserID > 0 {
		var user models.User
		if err := facades.Orm().Query().Where("id", filters.UserID).First(&user); err == nil {
			viewFilters.UserName = user.Name
			if viewFilters.UserName == "" {
				viewFilters.UserName = user.Email
			}
		}
	}
	facets, err := r.facets(filters)
	if err != nil {
		return views.RenderFailure(ctx, "activity facets", err)
	}
	rows, err := r.rows(filters, where, args, perPage, offset)
	if err != nil {
		return views.RenderFailure(ctx, "list activity", err)
	}
	data := views.ActivityIndexData{
		Filters: viewFilters,
		Actions: r.actions(),
		Teams:   selectedTeam(filters.TeamID),
		Actors:  facets.Actors,
		Pager:   views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/activity-logs", Query: viewFilters.Values(), PerPage: perPage},
	}
	for _, category := range facets.Categories {
		data.Categories = append(data.Categories, views.FacetCount{Name: category.Name, Count: category.Count})
	}
	for _, row := range rows {
		data.Rows = append(data.Rows, views.ActivityLogRow(row))
	}

	return views.Render(ctx, http.StatusOK, views.AdminActivity(p, data))
}

// facets counts entries per actor type and per action category.
// facetsTTL caches the sidebar counts and the total per filter set: they
// are GROUP BY / COUNT scans over the whole audit trail, and a few seconds
// of lag is fine for an audit view.
const facetsTTL = 30 * time.Second

func (f activityFilters) cacheKey(kind string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%+v", f))

	return "admin.activity." + kind + "." + hex.EncodeToString(sum[:12])
}

// total counts the filtered entries (cached, see facetsTTL).
func (r *ActivityLogController) total(filters activityFilters, where string, args []any) (int64, error) {
	var total int64
	err := services.RememberJSON(filters.cacheKey("total"), facetsTTL, func() (any, error) {
		return filters.query().Where(where, args...).Count()
	}, &total)

	return total, err
}

func (r *ActivityLogController) facets(filters activityFilters) (activityFacets, error) {
	var facets activityFacets
	err := services.RememberJSON(filters.cacheKey("facets"), facetsTTL, func() (any, error) {
		return r.countFacets(filters)
	}, &facets)

	return facets, err
}

func (r *ActivityLogController) countFacets(filters activityFilters) (activityFacets, error) {
	facets := activityFacets{Actors: map[string]int64{"user": 0, "admin": 0, "system": 0}, Categories: []activityCategory{}}

	withoutActor := filters
	withoutActor.ActorType = "all"
	where, args := withoutActor.where()
	var actors []struct {
		ActorType string
		Count     int64
	}
	if err := filters.query().Select("al.actor_type", "count(*) AS count").
		Where(where, args...).Group("al.actor_type").Get(&actors); err != nil {
		return facets, err
	}
	for _, row := range actors {
		facets.Actors[row.ActorType] = row.Count
	}

	withoutCategory := filters
	withoutCategory.Category = ""
	withoutCategory.Action = ""
	where, args = withoutCategory.where()
	var categories []struct {
		Category string
		Count    int64
	}
	if err := filters.query().Select("al.category", "count(*) AS count").
		Where(where, args...).Group("al.category").Get(&categories); err != nil {
		return facets, err
	}
	for _, row := range categories {
		facets.Categories = append(facets.Categories, activityCategory{Name: row.Category, Count: row.Count})
	}
	sort.Slice(facets.Categories, func(i, j int) bool {
		if facets.Categories[i].Count != facets.Categories[j].Count {
			return facets.Categories[i].Count > facets.Categories[j].Count
		}
		return facets.Categories[i].Name < facets.Categories[j].Name
	})

	return facets, nil
}

// rows queries one page of activity entries with actor/team display names (M8-2).
func (r *ActivityLogController) rows(filters activityFilters, where string, args []any, limit, offset int) ([]activityRow, error) {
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
		TeamID      uint64
		TeamName    string
	}
	// Deferred join: the page's ids are found first over the filters alone
	// (an index walk, OFFSET included), then only those rows are read in
	// full with their names. Deep pages no longer join and copy every row
	// they skip. A date range is walked on (created_at, id).
	order := "al.id DESC"
	if filters.From != "" || filters.To != "" {
		order = "al.created_at DESC, al.id DESC"
	}
	pageSQL, pageArgs := pageIDs(filters, where, args, order, limit, offset)
	if err := activityQuery().
		Select("al.id", "al.created_at", "al.actor_type", "al.action",
			"COALESCE(al.actor_id, 0) AS actor_id",
			"COALESCE(al.subject_type, '') AS subject_type", "COALESCE(al.subject_id, 0) AS subject_id",
			"COALESCE(al.ip, '') AS ip", "COALESCE(al.user_agent, '') AS user_agent",
			"COALESCE("+support.AsText("al.properties")+", '') AS properties",
			"COALESCE(au.name, uu.name, '') AS actor_name",
			"COALESCE(al.team_id, 0) AS team_id", "COALESCE(t.name, '') AS team_name").
		Join("JOIN ("+pageSQL+") page ON page.id = al.id", pageArgs...).
		OrderByRaw(order).Get(&found); err != nil {
		return nil, err
	}

	rows := make([]activityRow, 0, len(found))
	for _, row := range found {
		rows = append(rows, activityRow{
			ID: row.ID, CreatedAt: support.AdminStamp(row.CreatedAt, "Y-m-d H:i:s"), ActorType: row.ActorType,
			ActorID:   row.ActorID,
			ActorName: row.ActorName, Action: row.Action,
			SubjectType: row.SubjectType, SubjectID: row.SubjectID,
			TeamID: row.TeamID, TeamName: row.TeamName, IP: row.IP, UserAgent: row.UserAgent,
			Properties: row.Properties,
		})
	}

	return rows, nil
}

// pageIDs is the SQL of one page of matching ids (the derived table of the
// deferred join): with a search it carries the name joins the search reads.
func pageIDs(filters activityFilters, where string, args []any, order string, limit, offset int) (string, []any) {
	from := "activity_logs al"
	if filters.Query != "" {
		from += " LEFT JOIN admins au ON al.actor_type = 'admin' AND au.id = al.actor_id" +
			" LEFT JOIN users uu ON al.actor_type = 'user' AND uu.id = al.actor_id" +
			" LEFT JOIN teams t ON t.id = al.team_id"
	}

	return fmt.Sprintf("SELECT al.id FROM %s WHERE %s ORDER BY %s LIMIT %d OFFSET %d", from, where, order, limit, offset), args
}

// actions lists the distinct action values for the filter select (M8-2).
// actions lists the distinct action values for the filter select. DISTINCT
// over the whole audit table is a full scan, and new action names appear
// only with new code — so the list is cached for a few minutes.
func (r *ActivityLogController) actions() []string {
	raw, err := facades.Cache().Remember("admin.activity.actions", 5*time.Minute, func() (any, error) {
		var rows []struct {
			Action string
		}
		if err := facades.Orm().Query().Table("activity_logs").Distinct("action").OrderBy("action").Get(&rows); err != nil {
			return nil, err
		}
		names := make([]string, 0, len(rows))
		for _, row := range rows {
			names = append(names, row.Action)
		}

		return strings.Join(names, "\n"), nil
	})

	text, ok := raw.(string)
	if err != nil || !ok || text == "" {
		return []string{}
	}

	return strings.Split(text, "\n")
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

	days := support.DayRangeFrom(ctx)
	query := strings.TrimSpace(ctx.Request().Query("q"))
	if query != "" && days.From == "" && days.To == "" {
		// A text search scans every row it may match (names, JSON
		// properties): without dates it is bounded to the last 30 days,
		// shown in the date fields so the window is visible and adjustable.
		days.From = support.InZone(days.Zone, nil).SubDays(searchWindowDays - 1).ToDateString()
	}
	team, _ := strconv.ParseUint(ctx.Request().Query("team"), 10, 64)
	user, _ := strconv.ParseUint(ctx.Request().Query("user"), 10, 64)

	return activityFilters{
		TeamID:    uint(team),
		UserID:    uint(user),
		Action:    strings.TrimSpace(ctx.Request().Query("action")),
		ActorType: actorType,
		Category:  category,
		Query:     query,
		From:      days.From,
		To:        days.To,
	}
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
		// The <category>.<event> prefix, stored and indexed per row.
		clauses = append(clauses, "al.category = ?")
		args = append(args, r.Category)
	}

	if r.Query != "" {
		// Case-insensitive literal match: escape LIKE wildcards in the user's text.
		like := "%" + support.EscapeLike(r.Query) + "%"
		clauses = append(clauses, "(LOWER(al.action) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE(au.name, uu.name, '')) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE(t.name, '')) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE("+support.AsText("al.properties")+", '')) LIKE LOWER(?) ESCAPE '!')")
		args = append(args, like, like, like, like)
	}

	if r.TeamID > 0 {
		clauses = append(clauses, "al.team_id = ?")
		args = append(args, r.TeamID)
	}
	if r.UserID > 0 {
		clauses = append(clauses, "al.actor_type = 'user' AND al.actor_id = ?")
		args = append(args, r.UserID)
	}

	switch r.ActorType {
	case "user", "admin", "system":
		clauses = append(clauses, "al.actor_type = ?")
		args = append(args, r.ActorType)
	}

	dayClauses, dayArgs := support.DayRange{From: r.From, To: r.To}.Clauses("al.created_at")
	clauses = append(clauses, dayClauses...)
	args = append(args, dayArgs...)

	return strings.Join(clauses, " AND "), args
}
