package controllers

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type TeamController struct {
	teams       *services.TeamService
	invitations *services.InvitationService
	apiTokens   *services.ApiTokenService
}

func NewTeamController() *TeamController {
	return &TeamController{
		teams:       services.NewTeamService(),
		invitations: services.NewInvitationService(),
		apiTokens:   services.NewApiTokenService(),
	}
}

// ShowCreate renders the create-team page (§6) while the user owns fewer
// teams than limits.teams_per_user (D3).
func (r *TeamController) ShowCreate(ctx http.Context) http.Response {
	if !services.CanCreateTeam(support.User(ctx)) {
		support.FlashError(ctx, services.ErrTeamLimitReached.Error())
		return ctx.Response().Redirect(http.StatusFound, "/dashboard")
	}

	p := views.NewPage(ctx)
	p.Title = p.T("team.create.title")
	p.Crumbs = []views.Crumb{{Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.TeamCreate(p))
}

// Store creates a team with the actor as head user (§6, D11).
func (r *TeamController) Store(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"name": "required|max:100",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/teams/create")
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/teams/create")
	}

	user := support.User(ctx)
	team, err := r.teams.CreateTeam(user, strings.TrimSpace(ctx.Request().Input("name")))
	if errors.Is(err, services.ErrTeamLimitReached) {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/dashboard")
	}
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/teams/create")
	}

	if err := services.Log(ctx, "team.create", "team", &team.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "team.created")
	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/dashboard", team.ID))
}

// Dashboard renders the team overview (§6, M5-3) and makes the team the
// member's current one (D6).
func (r *TeamController) Dashboard(ctx http.Context) http.Response {
	team := support.Team(ctx)
	if err := r.teams.SwitchTo(support.User(ctx), team); err != nil {
		facades.Log().Error(fmt.Sprintf("switch team: %v", err))
	}

	p := views.NewPage(ctx)
	p.Title = team.Name
	p.Subtitle = p.T("team.dashboard.subtitle")
	p.Crumbs = []views.Crumb{{Label: team.Name}}

	slotsUsed := r.invitations.SlotsUsed(team)
	series := services.TeamDashboardSeries(team.ID, support.Zone(ctx))
	data := views.TeamDashboardData{
		Pending:        int(r.invitations.PendingCount(team)),
		SlotsUsed:      int(slotsUsed),
		InviteLimit:    services.TeamLimit(team, services.LimitTeamInvites),
		ActivitySeries: views.Series(series.Activity),
		MemberSeries:   views.Series(series.Members),
		HasInvite:      slotsUsed > 0,
		Renamed:        teamRenamed(team),
		CanMembers:     p.Team.IsOwner || ctxPermission(ctx, "manage_members"),
	}
	if p.Feature(services.FeatureBanners) {
		data.Banners = BannerSlides()
	}
	if p.Feature(services.FeatureNews) {
		data.News = NewsCards(support.User(ctx), services.NewNewsService().Latest(services.DashboardNewsCount()), 90)
	}

	memberTotal, err := r.memberCount(team, "")
	if err != nil {
		return views.RenderFailure(ctx, "count members", err)
	}
	data.MemberTotal = int(memberTotal)
	members, err := r.memberPage(team, "", views.DashboardMembers, 0, support.Zone(ctx))
	if err != nil {
		return views.RenderFailure(ctx, "list members", err)
	}
	activity, err := r.activityRows(team, teamActivityFilter{}, views.TeamActivityLimit, 0, support.Zone(ctx))
	if err != nil {
		return views.RenderFailure(ctx, "team activity", err)
	}
	for _, row := range members {
		member := row.(map[string]any)
		data.Members = append(data.Members, views.MemberRow{
			ID: member["id"].(uint), Name: member["name"].(string), Email: member["email"].(string),
			Role: member["role"].(string), IsOwner: member["isOwner"].(bool),
		})
	}
	for _, row := range activity {
		entry := row.(map[string]any)
		actor := teamActor(p, entry)
		actorType, _ := entry["actorType"].(string)
		data.Activity = append(data.Activity, p.NewActivityEntry(actor, entry["action"].(string), entry["createdAt"].(support.Stamp)).By(actorType))
	}

	return views.Render(ctx, http.StatusOK, views.TeamDashboard(p, data))
}

// ctxPermission reads one capability set by TeamAccess.
func ctxPermission(ctx http.Context, name string) bool {
	permissions, _ := ctx.Value("teamPermissions").(map[string]any)

	return permissions[name] == true
}

// activityRows lists the team's latest audit entries (M8-4).
// teamActivityFilter narrows the team audit trail: a date range, one member
// (as the actor) and one action category ("<category>.<event>").
type teamActivityFilter struct {
	Days     support.DayRange
	Member   uint
	Category string
}

// apply adds the filter to a query over activity_logs aliased as al.
func (f teamActivityFilter) apply(query orm.Query) orm.Query {
	clauses, args := f.Days.Clauses("al.created_at")
	for i, clause := range clauses {
		query = query.Where(clause, args[i])
	}
	if f.Member > 0 {
		query = query.Where("al.actor_type = 'user' AND al.actor_id = ?", f.Member)
	}
	if f.Category != "" {
		query = query.Where("al.category = ?", f.Category)
	}

	return query
}

func (r *TeamController) activityRows(team *models.Team, filter teamActivityFilter, limit, offset int, zone *time.Location) ([]any, error) {
	var entries []struct {
		ID          uint
		Action      string
		ActorType   string
		ActorName   string
		SubjectType string
		SubjectID   uint64
		CreatedAt   *carbon.DateTime
	}
	query := facades.Orm().Query().Table("activity_logs al").
		Join("LEFT JOIN users u ON al.actor_type = 'user' AND u.id = al.actor_id").
		Join("LEFT JOIN admins a ON al.actor_type = 'admin' AND a.id = al.actor_id").
		Select("al.id", "al.action", "al.created_at", "al.actor_type",
			"COALESCE(al.subject_type, '') AS subject_type", "COALESCE(al.subject_id, 0) AS subject_id",
			"COALESCE(NULLIF(u.name, ''), u.email, NULLIF(a.name, ''), a.email, '') AS actor_name").
		Where("al.team_id = ?", team.ID)
	if err := filter.apply(query).OrderByDesc("al.id").Limit(limit).Offset(offset).Get(&entries); err != nil {
		return nil, err
	}

	rows := make([]any, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, map[string]any{
			"id": entry.ID, "action": entry.Action, "actorName": entry.ActorName, "actorType": entry.ActorType,
			"subjectType": entry.SubjectType, "subjectId": entry.SubjectID,
			"createdAt": support.StampTime(zone, entry.CreatedAt, "Y-m-d H:i"),
		})
	}

	return rows, nil
}

// Activity lists the team's full audit trail with pagination (§6, M8-4).
func (r *TeamController) Activity(ctx http.Context) http.Response {
	team := support.Team(ctx)

	member, _ := strconv.ParseUint(ctx.Request().Query("member"), 10, 64)
	categories := r.activityCategories(team)
	category := ctx.Request().Query("category")
	if !slices.Contains(categories, category) {
		category = ""
	}
	filter := teamActivityFilter{Days: support.DayRangeFrom(ctx), Member: uint(member), Category: category}
	total, err := filter.apply(facades.Orm().Query().Table("activity_logs al").Where("al.team_id = ?", team.ID)).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count team activity", err)
	}
	page, pages, offset, perPage := support.Paginate(ctx, total)

	p := r.teamPage(ctx, "team.activity.title", "team.activity.subtitle")
	var entries []views.ActivityEntry
	rows, err := r.activityRows(team, filter, perPage, offset, support.Zone(ctx))
	if err != nil {
		return views.RenderFailure(ctx, "team activity", err)
	}
	for _, row := range rows {
		entry := row.(map[string]any)
		actor := teamActor(p, entry)
		actorType, _ := entry["actorType"].(string)
		entries = append(entries, p.NewActivityEntry(actor, entry["action"].(string), entry["createdAt"].(support.Stamp)).By(actorType))
	}

	memberValue := ""
	if filter.Member > 0 {
		memberValue = strconv.FormatUint(uint64(filter.Member), 10)
	}
	data := views.TeamActivityData{
		Entries: entries, Days: filter.Days, Member: memberValue, Category: category,
		Members: r.selectedMember(team, filter.Member), Categories: categories,
		Pager: views.Pager{
			Page: page, LastPage: pages, Total: total, Base: fmt.Sprintf("/teams/%d/activity", team.ID),
			Query:   url.Values{"from": {filter.Days.From}, "to": {filter.Days.To}, "member": {memberValue}, "category": {category}},
			PerPage: perPage,
		},
	}

	return views.Render(ctx, http.StatusOK, views.TeamActivity(p, data))
}

// activityCategories are the distinct "<category>" prefixes of the team's
// audit actions, sorted.
// activityCategories is the team's action categories for the filter,
// cached five minutes (a GROUP BY over the whole audit trail otherwise
// runs on every page view).
func (r *TeamController) activityCategories(team *models.Team) []string {
	categories := []string{}
	err := services.RememberJSON(fmt.Sprintf("team.activity.categories.%d", team.ID), 5*time.Minute, func() (any, error) {
		var rows []struct{ Category string }
		if err := facades.Orm().Query().Table("activity_logs").Select("category").Where("team_id", team.ID).Group("category").Get(&rows); err != nil {
			return nil, err
		}
		found := []string{}
		for _, row := range rows {
			if row.Category != "" {
				found = append(found, row.Category)
			}
		}
		slices.Sort(found)
		return found, nil
	}, &categories)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("team activity categories: %v", err))
	}

	return categories
}

// memberOptionsLimit caps one page of remote member-select results.
const memberOptionsLimit = 20

// MemberOptions answers the activity page's member select: up to 20 members
// whose name or email contains ?q=, by name. JSON {items: [{value, label}],
// more: bool}, like /admin/teams/options: the page never renders the whole
// team (thousands of members made it hundreds of kilobytes).
func (r *TeamController) MemberOptions(ctx http.Context) http.Response {
	team := support.Team(ctx)
	builder := facades.Orm().Query().Table("team_user tu").Join("JOIN users u ON u.id = tu.user_id").
		Select("u.id", "u.name", "u.email").Where("tu.team_id = ?", team.ID)
	if q := strings.TrimSpace(ctx.Request().Query("q")); q != "" {
		like := "%" + support.EscapeLike(q) + "%"
		builder = builder.Where("(LOWER(u.name) LIKE LOWER(?) ESCAPE '!' OR LOWER(u.email) LIKE LOWER(?) ESCAPE '!')", like, like)
	}

	var members []memberOption
	if err := builder.OrderBy("u.name").OrderBy("u.id").Limit(memberOptionsLimit + 1).Get(&members); err != nil {
		return views.RenderFailure(ctx, "get rows", err)
	}

	more := len(members) > memberOptionsLimit
	if more {
		members = members[:memberOptionsLimit]
	}
	items := make([]map[string]string, 0, len(members))
	for _, member := range members {
		option := member.option()
		items = append(items, map[string]string{"value": option.Value, "label": option.Label})
	}

	return ctx.Response().Header("Cache-Control", "no-store").Json(http.StatusOK, map[string]any{"items": items, "more": more})
}

// selectedMember is the one <option> the remote member select starts with:
// the member the trail is filtered by, if they are in the team.
func (r *TeamController) selectedMember(team *models.Team, id uint) []views.Option {
	if id == 0 {
		return nil
	}
	var member memberOption
	if err := facades.Orm().Query().Table("team_user tu").Join("JOIN users u ON u.id = tu.user_id").
		Select("u.id", "u.name", "u.email").Where("tu.team_id = ? AND u.id = ?", team.ID, id).
		Scan(&member); err != nil || member.ID == 0 {
		return nil
	}

	return []views.Option{member.option()}
}

// memberOption is a member as a select option: the name, or the email
// when the name is empty.
type memberOption struct {
	ID    uint
	Name  string
	Email string
}

func (m memberOption) option() views.Option {
	label := m.Name
	if label == "" {
		label = m.Email
	}

	return views.Option{Value: strconv.FormatUint(uint64(m.ID), 10), Label: label}
}

// teamRenamed reports whether the team row changed since creation (only renames touch it, M5-3).
func teamRenamed(team *models.Team) bool {
	if team.UpdatedAt == nil || team.CreatedAt == nil {
		return false
	}

	return team.UpdatedAt.Timestamp() > team.CreatedAt.Timestamp()
}

// SettingsGeneral renders rename/delete controls (§6).
func (r *TeamController) SettingsGeneral(ctx http.Context) http.Response {
	p := r.teamPage(ctx, "team.settings.general.title", "team.settings.general.subtitle")

	return views.Render(ctx, http.StatusOK, views.TeamGeneral(p, p.Team.IsOwner || p.Team.CanManageSettings))
}

// Update renames the team (manage_settings, §5 matrix).
func (r *TeamController) Update(ctx http.Context) http.Response {
	team := support.Team(ctx)

	validator, err := ctx.Request().Validate(map[string]any{
		"name": "required|max:100",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/general", team.ID))
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/general", team.ID))
	}

	if err := r.teams.RenameTeam(support.User(ctx), team, strings.TrimSpace(ctx.Request().Input("name"))); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/general", team.ID))
	}

	if err := services.Log(ctx, "team.rename", "team", &team.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "team.renamed")
	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/general", team.ID))
}

// Destroy deletes the team (owner only, I1).
func (r *TeamController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)

	if err := r.teams.DeleteTeam(support.User(ctx), team); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/general", team.ID))
	}

	if err := services.Log(ctx, "team.delete", "team", &team.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "team.deleted")
	return ctx.Response().Redirect(http.StatusFound, "/dashboard")
}

// Members renders the member & permissions table plus pending invitations (§6, M3-3).
func (r *TeamController) Members(ctx http.Context) http.Response {
	team := support.Team(ctx)

	p := r.teamPage(ctx, "team.members.title", "team.members.subtitle")
	role, _ := ctx.Value("teamRole").(string)
	data := views.MembersData{
		SlotsUsed:   int(r.invitations.SlotsUsed(team)),
		InviteLimit: services.TeamLimit(team, services.LimitTeamInvites),
		Roles:       services.AssignableRoles,
		UserID:      support.User(ctx).ID,
		CanInvite:   p.Team.IsOwner || ctxPermission(ctx, "manage_members"),
		IsAdmin:     role == services.RoleAdmin,
		RoleFilter:  ctx.Request().Query("role"),
	}
	all, err := r.memberCount(team, "")
	if err != nil {
		return views.RenderFailure(ctx, "count members", err)
	}
	data.Total = int(all)
	filtered := all
	if data.RoleFilter != "" {
		if filtered, err = r.memberCount(team, data.RoleFilter); err != nil {
			return views.RenderFailure(ctx, "count members", err)
		}
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, filtered)
	data.Pager = views.Pager{Page: page, LastPage: lastPage, Total: filtered, Base: p.TeamURL("/settings/members"), Query: url.Values{"role": {data.RoleFilter}}, PerPage: perPage}
	rows, err := r.memberPage(team, data.RoleFilter, perPage, offset, support.Zone(ctx))
	if err != nil {
		return views.RenderFailure(ctx, "list members", err)
	}
	for _, row := range rows {
		member := row.(map[string]any)
		data.Members = append(data.Members, views.MemberRow{
			ID: member["id"].(uint), Name: member["name"].(string), Email: member["email"].(string),
			Role: member["role"].(string), IsOwner: member["isOwner"].(bool),
			Joined: member["joined"].(support.Stamp), LastLogin: member["lastLogin"].(support.Stamp),
		})
	}
	for _, row := range r.pendingRows(team) {
		invitation := row.(map[string]any)
		data.Pending = append(data.Pending, views.PendingRow{
			ID: invitation["id"].(uint), Email: invitation["email"].(string),
			Role: invitation["role"].(string), Expired: invitation["expired"].(bool),
		})
	}

	return views.Render(ctx, http.StatusOK, views.TeamMembers(p, data))
}

// pendingRows lists outstanding invitations for the members page (M3-3).
func (r *TeamController) pendingRows(team *models.Team) []any {
	var invitations []models.TeamInvitation
	if err := facades.Orm().Query().
		Where("team_id", team.ID).
		WhereNull("accepted_at").
		OrderBy("id").
		Get(&invitations); err != nil {
		return []any{}
	}

	rows := make([]any, 0, len(invitations))
	for _, invitation := range invitations {
		rows = append(rows, map[string]any{
			"id":        invitation.ID,
			"email":     invitation.Email,
			"role":      invitation.Role,
			"expiresAt": invitation.ExpiresAt,
			"expired":   support.TokenExpired(invitation.ExpiresAt),
		})
	}

	return rows
}

// UpdateMember sets a member's role — owner only (I1).
func (r *TeamController) UpdateMember(ctx http.Context) http.Response {
	team := support.Team(ctx)
	member := r.routeMember(ctx, team)
	if member == nil {
		support.FlashError(ctx, "team.not_found")
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/members", team.ID))
	}

	role := ctx.Request().Input("role")
	if err := r.teams.SetRole(support.User(ctx), team, member, role); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/members", team.ID))
	}

	props := map[string]any{"role": services.NormalizeRole(role)}
	if err := services.Log(ctx, "member.permissions_changed", "user", &member.ID, &team.ID, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "team.permissions_updated")
	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/members", team.ID))
}

// DestroyMember removes a member (manage_members) or lets the actor leave (self, I2).
func (r *TeamController) DestroyMember(ctx http.Context) http.Response {
	team := support.Team(ctx)
	user := support.User(ctx)
	member := r.routeMember(ctx, team)
	if member == nil {
		support.FlashError(ctx, "team.not_found")
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/members", team.ID))
	}

	var err error
	if member.ID == user.ID {
		err = r.teams.LeaveTeam(user, team)
	} else {
		err = r.teams.RemoveMember(user, team, member)
	}
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/members", team.ID))
	}

	action := "member.remove"
	if member.ID == user.ID {
		action = "member.left"
	}
	if err := services.Log(ctx, action, "user", &member.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "team.member_removed")

	if member.ID == user.ID {
		return ctx.Response().Redirect(http.StatusFound, "/dashboard")
	}

	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/settings/members", team.ID))
}

// routeMember resolves {user} to a member of the team, nil otherwise.
func (r *TeamController) routeMember(ctx http.Context, team *models.Team) *models.User {
	var member models.User
	if err := facades.Orm().Query().Where("id", ctx.Request().Route("user")).FirstOrFail(&member); err != nil {
		return nil
	}

	if !services.IsMember(team, &member) {
		return nil
	}

	return &member
}

// memberQuery is the team's members joined to their user rows, optionally
// one role ("owner" is the team's owner).
func (r *TeamController) memberQuery(team *models.Team, role string) contractsorm.Query {
	q := facades.Orm().Query().Table("team_user tu").Join("JOIN users u ON u.id = tu.user_id").Where("tu.team_id = ?", team.ID)
	switch {
	case role == services.RoleOwner:
		q = q.Where("u.id = ?", team.OwnerID)
	case role != "":
		q = q.Where("tu.role = ? AND u.id <> ?", role, team.OwnerID)
	}

	return q
}

// memberCount is how many members memberQuery finds, from team_user alone:
// every row has its user (the foreign key cascades), so the join would only
// make the count slower.
func (r *TeamController) memberCount(team *models.Team, role string) (int64, error) {
	q := facades.Orm().Query().Table("team_user").Where("team_id = ?", team.ID)
	switch {
	case role == services.RoleOwner:
		q = q.Where("user_id = ?", team.OwnerID)
	case role != "":
		q = q.Where("role = ? AND user_id <> ?", role, team.OwnerID)
	}
	return q.Count()
}

// memberPage is one page of the team's members (limit 0 = all), optionally
// one role. One query: members join their user rows.
func (r *TeamController) memberPage(team *models.Team, role string, limit, offset int, zone *time.Location) ([]any, error) {
	var members []struct {
		ID          uint
		Name        string
		Email       string
		Role        string
		JoinedAt    *carbon.DateTime
		LastLoginAt *carbon.DateTime
	}
	page := r.memberQuery(team, role).Select("u.id", "u.name", "u.email", "tu.role", "tu.created_at AS joined_at", "u.last_login_at").OrderBy("tu.id")
	if limit > 0 {
		page = page.Limit(limit).Offset(offset)
	}
	if err := page.Get(&members); err != nil {
		return nil, err
	}

	rows := make([]any, 0, len(members))
	for _, member := range members {
		role := member.Role
		if team.OwnerID == member.ID {
			role = services.RoleOwner
		}
		rows = append(rows, map[string]any{
			"id":        member.ID,
			"name":      member.Name,
			"email":     member.Email,
			"isOwner":   role == services.RoleOwner,
			"role":      role,
			"joined":    support.StampTime(zone, member.JoinedAt, "Y-m-d H:i"),
			"lastLogin": support.StampTime(zone, member.LastLoginAt, "Y-m-d H:i"),
		})
	}

	return rows, nil
}

func (r *TeamController) ApiDocumentation(ctx http.Context) http.Response {
	if !r.canManageTokens(ctx) {
		return views.MemberErrorPage(ctx, http.StatusForbidden)
	}
	p := r.teamPage(ctx, "developers.api.title", "")
	p.Crumbs = append(p.Crumbs[:1], views.Crumb{Label: p.T("team.settings.api.title"), Href: p.TeamURL("/settings/api")}, views.Crumb{Label: p.Title})

	return views.Render(ctx, http.StatusOK, views.ApiDocumentation(p, support.AppURL()+"/api/v1"))
}

// SettingsApi renders the team's API token page (§6, I15, M14-3) — owner or
// manage_settings only.
func (r *TeamController) SettingsApi(ctx http.Context) http.Response {
	if !r.canManageTokens(ctx) {
		return views.MemberErrorPage(ctx, http.StatusForbidden)
	}

	status := ctx.Request().Query("status")
	if status != "active" && status != "expired" && status != "revoked" {
		status = ""
	}
	team := support.Team(ctx)
	_, filtered := r.apiTokens.Page(team, status, 1, 0)
	page, lastPage, offset, perPage := support.Paginate(ctx, filtered)
	tokens, _ := r.apiTokens.Page(team, status, perPage, offset)
	rows := make([]views.TokenRow, 0, len(tokens))
	for index := range tokens {
		rows = append(rows, apiTokenRow(&tokens[index], support.Zone(ctx)))
	}
	pager := views.Pager{Page: page, LastPage: lastPage, Total: filtered, Base: fmt.Sprintf("/teams/%d/settings/api", team.ID), Query: url.Values{"status": {status}}, PerPage: perPage}

	return views.Render(ctx, http.StatusOK, views.TeamAPI(r.teamPage(ctx, "team.settings.api.title", "team.settings.api.subtitle"), views.TokensData{
		Rows: rows, Status: status, Total: int(r.apiTokens.Count(team)), Pager: pager,
		Active: int(r.apiTokens.ActiveCount(team)), Limit: services.TeamLimit(team, services.LimitAPITokens),
	}))
}

// StoreApiToken mints a token; the raw value flashes exactly once (I15, M14-3).
func (r *TeamController) StoreApiToken(ctx http.Context) http.Response {
	team := support.Team(ctx)
	user := support.User(ctx)
	page := fmt.Sprintf("/teams/%d/settings/api", team.ID)

	validator, err := ctx.Request().Validate(map[string]any{
		"name": "required|string|max:100",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	var expiresAt *carbon.DateTime
	if value := strings.TrimSpace(ctx.Request().Input("expires_at")); value != "" {
		// A day in the display timezone (its start), stored in UTC.
		parsed := carbon.Parse(value, support.Zone(ctx).String())
		if parsed.HasError() || parsed.IsZero() {
			support.FlashErrors(ctx, map[string]string{"expires_at": "team.settings.api.expires_invalid"})
			return ctx.Response().Redirect(http.StatusFound, page)
		}
		if !parsed.Gt(carbon.Now()) {
			support.FlashErrors(ctx, map[string]string{"expires_at": "team.settings.api.expires_past"})
			return ctx.Response().Redirect(http.StatusFound, page)
		}

		expiresAt = support.StoredTime(parsed)
	}

	raw, token, err := r.apiTokens.Create(user, team, strings.TrimSpace(ctx.Request().Input("name")), expiresAt)
	var full *services.TokenLimitError
	if errors.As(err, &full) {
		lang := facades.Lang(ctx)
		lang.SetLocale(services.VisitorLocale(ctx))
		support.FlashError(ctx, lang.Get(full.Error(), translation.Option{Replace: map[string]string{"n": strconv.Itoa(full.Limit)}}))
		return ctx.Response().Redirect(http.StatusFound, page)
	}
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	if err := services.Log(ctx, "api_token.created", "api_token", &token.ID, &team.ID, map[string]any{"name": token.Name}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashApiToken(ctx, raw)
	support.FlashSuccess(ctx, "team.api.created")

	return ctx.Response().Redirect(http.StatusFound, page)
}

// DestroyApiToken revokes one token (I15, M14-3).
func (r *TeamController) DestroyApiToken(ctx http.Context) http.Response {
	team := support.Team(ctx)
	user := support.User(ctx)
	page := fmt.Sprintf("/teams/%d/settings/api", team.ID)

	var token models.ApiToken
	if err := facades.Orm().Query().
		Where("team_id", team.ID).
		Where("id", ctx.Request().Route("token")).
		FirstOrFail(&token); err != nil {
		support.FlashError(ctx, "team.api.not_found")
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	if err := r.apiTokens.Revoke(user, team, &token); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	if err := services.Log(ctx, "api_token.revoked", "api_token", &token.ID, &team.ID, map[string]any{"name": token.Name}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "team.api.revoked")
	return ctx.Response().Redirect(http.StatusFound, page)
}

// canManageTokens reports owner or manage_settings (I15).
func (r *TeamController) canManageTokens(ctx http.Context) bool {
	return services.Allows(services.AbilityManageSettings, support.Team(ctx), support.User(ctx))
}

// apiTokenRow shapes one token for the settings table (M14-3).
func apiTokenRow(token *models.ApiToken, zone *time.Location) views.TokenRow {
	return views.TokenRow{
		ID:       token.ID,
		Name:     token.Name,
		Created:  support.StampTime(zone, token.CreatedAt, "Y-m-d H:i"),
		LastUsed: support.StampTime(zone, token.LastUsedAt, "Y-m-d H:i"),
		Expires:  support.StampTime(zone, token.ExpiresAt, "Y-m-d"),
		Revoked:  token.RevokedAt != nil,
		Expired:  token.RevokedAt == nil && token.ExpiresAt != nil && token.ExpiresAt.Lt(carbon.Now()),
	}
}

// teamPage builds a team page context: title/subtitle keys and the crumbs.
func (r *TeamController) teamPage(ctx http.Context, titleKey, subtitleKey string) *views.Page {
	p := views.NewPage(ctx)
	p.Title = p.T(titleKey)
	p.Subtitle = p.T(subtitleKey)
	p.Crumbs = []views.Crumb{{Label: p.Team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.Title}}

	return p
}

// teamActor names who did an audit entry for team pages: the member, an
// admin marked as such (support work, e.g. impersonation), or the system.
func teamActor(p *views.Page, entry map[string]any) string {
	name, _ := entry["actorName"].(string)
	switch entry["actorType"] {
	case "admin":
		if name == "" {
			name = p.T("team.activity.actor_admin")
		}
		return p.Tf("team.activity.admin_actor", map[string]string{"name": name})
	case "system":
		return p.T("team.activity.actor_system")
	}
	if name == "" {
		return p.T("team.dashboard.someone")
	}

	return name
}
