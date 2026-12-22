package admin

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type UserController struct {
	users *services.UserService
}

func NewUserController() *UserController {
	return &UserController{
		users: services.NewUserService(),
	}
}

// userFilters are the query-string filters shared by the list and the CSV export (M7-1).
type userFilters struct {
	Query     string
	Status    string
	Days      support.DayRange // joined (created_at)
	TwoFactor string           // "" | on | off
	Verified  string           // "" | yes | no (email)
	Inactive  string           // "" | 30 | 90 (days without sign-in, never counts) | never
	TeamID    uint             // member of this team
	KYC       string           // "" | none | pending | approved | rejected (latest submission)
}

// kycStatusSQL is a user's KYC status: their newest submission's, or none.
const kycStatusSQL = "COALESCE((SELECT k.status FROM kyc_submissions k WHERE k.user_id = u.id ORDER BY k.id DESC LIMIT 1), 'none')"

// Values is the filter query string (pager links, CSV export).
func (r userFilters) Values() url.Values {
	values := url.Values{}
	set := func(key, value string) {
		if value != "" {
			values.Set(key, value)
		}
	}
	set("q", r.Query)
	set("status", strings.TrimPrefix(r.Status, "all"))
	set("from", r.Days.From)
	set("to", r.Days.To)
	set("two_factor", r.TwoFactor)
	set("verified", r.Verified)
	set("inactive", r.Inactive)
	set("kyc", r.KYC)
	if r.TeamID > 0 {
		values.Set("team", strconv.FormatUint(uint64(r.TeamID), 10))
	}

	return values
}

// userRow is one rendered row of the user list (M7-1).
type userRow struct {
	ID        uint             `json:"id"`
	Name      string           `json:"name"`
	Email     string           `json:"email"`
	Teams     int64            `json:"teams"`
	TeamList  []map[string]any `json:"teamList"`
	Status    string           `json:"status"`
	LastLogin support.Stamp    `json:"lastLogin"`
	CreatedAt support.Stamp    `json:"createdAt"`
	TwoFactor bool             `json:"twoFactor"`
	Verified  bool             `json:"verified"`
	KYC       string           `json:"kyc"`
}

type userPagination struct {
	Page     int   `json:"page"`
	PerPage  int   `json:"perPage"`
	Total    int64 `json:"total"`
	LastPage int   `json:"lastPage"`
}

type userFilterProps struct {
	Query  string `json:"q"`
	Status string `json:"status"`
}

// Index renders the searchable, filterable user list (§6, M7-1).
func (r *UserController) Index(ctx http.Context) http.Response {
	filters := r.filters(ctx)
	where, args := filters.where()

	total, err := facades.Orm().Query().Table("users u").Where(where, args...).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count users u", err)
	}

	page, lastPage, offset, perPage := support.Paginate(ctx, total)

	rows, err := r.rows(where, args, perPage, offset)
	if err == nil {
		err = r.attachTeams(rows)
	}
	if err != nil {
		return views.RenderFailure(ctx, "list users", err)
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.users.title")
	p.Subtitle = p.T("admin.users.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	data := views.UsersIndexData{
		Query:     filters.Query,
		Status:    filters.Status,
		From:      filters.Days.From,
		To:        filters.Days.To,
		TwoFactor: filters.TwoFactor,
		Verified:  filters.Verified,
		Inactive:  filters.Inactive,
		KYC:       filters.KYC,
		Team:      views.IDValue(filters.TeamID),
		Teams:     selectedTeam(filters.TeamID),
		Pager:     views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/users", Query: filters.Values(), PerPage: perPage},
	}
	for _, row := range rows {
		item := views.UserListRow{ID: row.ID, Name: row.Name, Email: row.Email, Suspended: row.Status == "suspended", LastLogin: row.LastLogin, Joined: row.CreatedAt,
			TwoFactor: row.TwoFactor, Verified: row.Verified, KYC: row.KYC}
		for _, team := range row.TeamList {
			item.Teams = append(item.Teams, views.TeamRef{ID: team["id"].(uint), Name: team["name"].(string)})
		}
		data.Rows = append(data.Rows, item)
	}

	return views.Render(ctx, http.StatusOK, views.AdminUsersIndex(p, data))
}

// Export streams the whole filtered set as CSV (all rows, no pagination, M7-1).
func (r *UserController) Export(ctx http.Context) http.Response {
	filters := r.filters(ctx)
	where, args := filters.where()

	// The filters go in the log without the search text (a name or an email).
	rows, err := facades.Orm().Query().Table("users u").Where(where, args...).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count users u", err)
	}
	logged := map[string]any{}
	for key, value := range filters.Values() {
		logged[key] = value[0]
	}
	if filters.Query != "" {
		logged["q"] = true
	}
	if err := services.Log(ctx, "admin.users_exported", "", nil, nil, map[string]any{"rows": rows, "filters": logged}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	ctx.Response().
		Header("Content-Type", "text/csv; charset=utf-8").
		Header("Content-Disposition", `attachment; filename="users.csv"`)

	return support.Stream(ctx, http.StatusOK, "users.csv", func(w http.StreamWriter) error {
		writer := csv.NewWriter(w)
		defer writer.Flush()

		// Times are in the display timezone, named in their headers.
		zone := " (" + support.AppZone().String() + ")"
		if err := writer.Write([]string{"id", "name", "email", "status", "teams", "last_login_at" + zone, "created_at" + zone}); err != nil {
			return err
		}
		// Walk the users by id in batches: the whole table is never held
		// in memory, however many users there are.
		const batch = 1000
		lastID := uint(0)
		for {
			rows, err := r.rows(where+" AND u.id > ?", append(slices.Clone(args), lastID), batch, 0)
			if err != nil {
				// A cut-short file must not pass for the whole list.
				return err
			}
			for _, row := range rows {
				if err := writer.Write([]string{
					strconv.FormatUint(uint64(row.ID), 10), csvSafe(row.Name), csvSafe(row.Email), row.Status,
					strconv.FormatInt(row.Teams, 10), row.LastLogin.Text, row.CreatedAt.Text,
				}); err != nil {
					return err
				}
			}
			if len(rows) < batch {
				return nil
			}
			lastID = rows[len(rows)-1].ID
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
		}
	})
}

// ExportData downloads the user's data bundle as a file attachment (I17, D15, M13-3).
func (r *UserController) ExportData(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	bundle, err := r.users.Export(user)
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/users/%d", user.ID))
	}

	if err := services.Log(ctx, "user.exported", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	payload, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/users/%d", user.ID))
	}

	return ctx.Response().
		Header("Content-Disposition", fmt.Sprintf(`attachment; filename="user-%d-data.json"`, user.ID)).
		Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

// rows queries the user list with teams count; limit 0 returns all rows (M7-1).
func (r *UserController) rows(where string, args []any, limit, offset int) ([]userRow, error) {
	query := facades.Orm().Query().Table("users u").
		Select("u.id", "u.name", "u.email", "u.suspended_at", "u.last_login_at", "u.created_at", "u.totp_confirmed_at", "u.email_verified_at",
			"(SELECT count(*) FROM team_user tu WHERE tu.user_id = u.id) AS teams",
			kycStatusSQL+" AS kyc").
		Where(where, args...).OrderBy("u.id")
	if limit > 0 {
		query = query.Limit(limit).Offset(offset)
	}

	var found []struct {
		ID              uint
		Name            string
		Email           string
		SuspendedAt     *carbon.DateTime
		LastLoginAt     *carbon.DateTime
		CreatedAt       *carbon.DateTime
		TotpConfirmedAt *carbon.DateTime
		EmailVerifiedAt *carbon.DateTime
		Teams           int64
		KYC             string
	}
	if err := query.Get(&found); err != nil {
		return nil, err
	}

	rows := make([]userRow, 0, len(found))
	for _, user := range found {
		row := userRow{ID: user.ID, Name: user.Name, Email: user.Email, Teams: user.Teams, Status: "active",
			TwoFactor: user.TotpConfirmedAt != nil, Verified: user.EmailVerifiedAt != nil, KYC: user.KYC}
		if user.SuspendedAt != nil {
			row.Status = "suspended"
		}
		row.LastLogin = support.AdminStamp(user.LastLoginAt, "Y-m-d H:i")
		row.CreatedAt = support.AdminStamp(user.CreatedAt, "Y-m-d H:i")
		rows = append(rows, row)
	}

	return rows, nil
}

// Show renders the user detail page: profile, memberships, recent activity (§6, M7-2).
func (r *UserController) Show(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	p := r.detailPage(ctx, user)
	activity, activityPager, err := r.activityPage(ctx, p, user)
	if err != nil {
		return views.RenderFailure(ctx, "user activity", err)
	}
	memberships, err := r.membershipRows(user)
	if err != nil {
		return views.RenderFailure(ctx, "user memberships", err)
	}

	devices, err := services.NewDeviceService().Active(user)
	if err != nil {
		return views.RenderFailure(ctx, "user devices", err)
	}

	return views.Render(ctx, http.StatusOK, views.AdminUserShow(p, views.UserShowData{
		User:          r.detail(user),
		Form:          views.UserForm{Name: user.Name, Email: user.Email, Locale: user.Locale, Errors: p.Errors},
		Memberships:   memberships,
		Activity:      activity,
		ActivityPager: activityPager,
		Devices:       views.DeviceRows(devices, 0, support.AppZone()),
	}))
}

// SignOutDevices signs the user out of every device (feature "devices").
func (r *UserController) SignOutDevices(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	count, err := services.NewDeviceService().RevokeOthers(user, 0)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/users/%d", user.ID))
	}
	if err := services.Log(ctx, "device.revoked_by_admin", "user", &user.ID, nil, map[string]any{"count": count}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "admin.users.devices_revoked")

	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/users/%d", user.ID))
}

func (r *UserController) detailPage(ctx http.Context, user *models.User) *views.Page {
	p := views.NewAdminPage(ctx)
	p.Title = user.Name
	if p.Title == "" {
		p.Title = user.Email
	}
	p.Subtitle = user.Email
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("admin.users.title"), Href: "/admin/users"},
		{Label: p.Title},
	}

	return p
}

func (r *UserController) notFound(ctx http.Context) http.Response {
	return views.RenderError(ctx, http.StatusNotFound)
}

// Update edits name, email and locale (M7-2). A direct email change sets
// email_verified_at (I6 exception: an admin action is trusted) and is logged.
func (r *UserController) Update(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	back := fmt.Sprintf("/admin/users/%d", user.ID)

	validator, err := ctx.Request().Validate(map[string]any{
		"name":   "required|string|max:255",
		"email":  "required|email|max:255",
		"locale": "required|in:en,id",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, back)
	}
	if validator.Fails() {
		errs := support.FlattenErrors(validator.Errors().All())
		if views.IsHtmx(ctx) {
			p := r.detailPage(ctx, user)
			form := views.UserForm{Name: ctx.Request().Input("name"), Email: ctx.Request().Input("email"), Locale: ctx.Request().Input("locale"), Errors: errs}
			return views.Render(ctx, http.StatusUnprocessableEntity, views.AdminUserForm(p, r.detail(user), form))
		}
		support.FlashErrors(ctx, errs)
		return ctx.Response().Redirect(http.StatusFound, back)
	}

	emailChanged := services.NormalizeEmail(ctx.Request().Input("email")) != user.Email

	if err := r.users.Update(user, ctx.Request().Input("name"), ctx.Request().Input("email"), ctx.Request().Input("locale")); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, back)
	}

	props := map[string]any{"email_changed": emailChanged}
	if err := services.Log(ctx, "admin.user_edited", "user", &user.ID, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.users.updated")
	return ctx.Response().Redirect(http.StatusFound, back)
}

// Suspend blocks the account and revokes outstanding tokens (I9, M7-2).
func (r *UserController) Suspend(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	back := fmt.Sprintf("/admin/users/%d", user.ID)

	if err := r.users.Suspend(user); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, back)
	}

	if err := services.Log(ctx, "admin.user_suspended", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.users.suspended")
	return ctx.Response().Redirect(http.StatusFound, back)
}

// Unsuspend clears the suspension block (M7-2).
func (r *UserController) Unsuspend(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	back := fmt.Sprintf("/admin/users/%d", user.ID)

	if err := r.users.Unsuspend(user); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, back)
	}

	if err := services.Log(ctx, "admin.user_unsuspended", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.users.unsuspended")
	return ctx.Response().Redirect(http.StatusFound, back)
}

// Destroy deletes the user; blocked while they own teams (I9, M7-2).
func (r *UserController) Destroy(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	if err := r.users.Delete(user); err != nil {
		if errors.Is(err, services.ErrUserGone) {
			support.FlashSuccess(ctx, "admin.users.deleted")
			return ctx.Response().Redirect(http.StatusFound, "/admin/users")
		}
		if errors.Is(err, services.ErrUserOwnsTeams) {
			support.FlashServiceError(ctx, err)
			return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/users/%d", user.ID))
		}

		support.FlashError(ctx, "app.errors.server")

		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/users/%d", user.ID))
	}

	if err := services.Log(ctx, "user.deleted", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.users.deleted")
	return ctx.Response().Redirect(http.StatusFound, "/admin/users")
}

// Impersonate swaps the admin session onto the target user (§4.3, D9, I10, M7-3).
func (r *UserController) Impersonate(ctx http.Context) http.Response {
	user, ok := r.findUser(ctx)
	if !ok {
		return r.notFound(ctx)
	}

	back := fmt.Sprintf("/admin/users/%d", user.ID)

	// I10: only users, never suspended.
	if user.SuspendedAt != nil {
		support.FlashError(ctx, "admin.users.impersonate_suspended")
		return ctx.Response().Redirect(http.StatusFound, back)
	}

	adminID := support.Admin(ctx).ID
	support.LogoutGuard(ctx, support.AdminGuard)
	support.LoginUser(ctx, user.ID)
	ctx.Request().Session().Put(support.ImpersonatorKey, adminID)

	if err := services.Log(ctx, "impersonation.start", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	return ctx.Response().Redirect(http.StatusFound, "/dashboard")
}

// findUser resolves the {user} route parameter (M7-2).
func (r *UserController) findUser(ctx http.Context) (*models.User, bool) {
	id, _ := strconv.Atoi(ctx.Request().Route("user"))

	var user models.User
	if id < 1 || facades.Orm().Query().Where("id", id).FirstOrFail(&user) != nil {
		return nil, false
	}

	return &user, true
}

// detail shapes the user block for the detail page (M7-2).
func (r *UserController) detail(user *models.User) views.UserDetail {
	detail := views.UserDetail{ID: user.ID, Name: user.Name, Email: user.Email, Locale: user.Locale, Timezone: user.Timezone, Suspended: user.SuspendedAt != nil}
	if user.EmailVerifiedAt != nil {
		detail.VerifiedAt = support.AdminStamp(user.EmailVerifiedAt, "Y-m-d H:i:s")
	}
	if user.LastLoginAt != nil {
		detail.LastLogin = support.AdminStamp(user.LastLoginAt, "Y-m-d H:i:s")
	}
	detail.KYC = "none"
	if latest := services.NewKYCService().Latest(user); latest != nil {
		detail.KYC, detail.KYCID = latest.Status, latest.ID
	}

	return detail
}

// membershipRows lists the user's teams with permission flags (M7-2).
func (r *UserController) membershipRows(user *models.User) ([]views.MembershipRow, error) {
	var rows []struct {
		TeamID   uint
		TeamName string
		OwnerID  uint
		Role     string
	}
	if err := facades.Orm().Query().Table("team_user tu").
		Join("JOIN teams t ON t.id = tu.team_id").
		Select("t.id AS team_id", "t.name AS team_name", "t.owner_id", "tu.role").
		Where("tu.user_id = ?", user.ID).OrderBy("t.id").Get(&rows); err != nil {
		return nil, err
	}

	memberships := make([]views.MembershipRow, 0, len(rows))
	for _, row := range rows {
		role := row.Role
		if row.OwnerID == user.ID {
			role = services.RoleOwner
		}
		permissions := map[string]bool{}
		for flag, on := range services.RolePermissions(row.Role).Map() {
			permissions[flag] = on == true
		}
		memberships = append(memberships, views.MembershipRow{
			TeamID: row.TeamID, TeamName: row.TeamName, Role: role, IsOwner: row.OwnerID == user.ID, Permissions: permissions,
		})
	}

	return memberships, nil
}

// activityPage is one page (?page=, ?per_page=) of the user's trail: what
// they did and what was done to their account, newest first (M7-2).
func (r *UserController) activityPage(ctx http.Context, p *views.Page, user *models.User) ([]views.ActivityEntry, views.Pager, error) {
	const mine = "(actor_type = 'user' AND actor_id = ?) OR (subject_type = 'user' AND subject_id = ?)"
	total, err := facades.Orm().Query().Table("activity_logs").Where(mine, user.ID, user.ID).Count()
	if err != nil {
		return nil, views.Pager{}, err
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	pager := views.Pager{Page: page, LastPage: lastPage, Total: total, Base: fmt.Sprintf("/admin/users/%d", user.ID), PerPage: perPage}

	var rows []struct {
		ID        uint
		Action    string
		ActorType string
		CreatedAt *carbon.DateTime
	}
	if err := facades.Orm().Query().Table("activity_logs").
		Select("id", "action", "actor_type", "created_at").
		Where(mine, user.ID, user.ID).
		OrderByDesc("id").Limit(perPage).Offset(offset).Get(&rows); err != nil {
		return nil, views.Pager{}, err
	}

	activity := make([]views.ActivityEntry, 0, len(rows))
	for _, row := range rows {
		actor := user.Name
		switch row.ActorType {
		case "admin":
			actor = p.T("ui.admin.badge")
		case "system":
			actor = p.T("admin.dashboard.system")
		default:
			if actor == "" {
				actor = user.Email
			}
		}
		activity = append(activity, p.NewActivityEntry(actor, row.Action, support.AdminStamp(row.CreatedAt, "Y-m-d H:i")).By(row.ActorType))
	}

	return activity, pager, nil
}

// attachTeams fills each row's team list (id + name) so the panel can link to
// team pages (M7-1). One query for the whole page.
func (r *UserController) attachTeams(rows []userRow) error {
	ids := make([]any, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return nil
	}

	var found []struct {
		UserID uint
		TeamID uint
		Name   string
	}
	if err := facades.Orm().Query().Table("team_user tu").
		Join("JOIN teams t ON t.id = tu.team_id").
		Select("tu.user_id", "t.id AS team_id", "t.name").
		WhereIn("tu.user_id", ids).Get(&found); err != nil {
		return err
	}

	byUser := map[uint][]map[string]any{}
	for _, row := range found {
		byUser[row.UserID] = append(byUser[row.UserID], map[string]any{"id": row.TeamID, "name": row.Name})
	}

	for i := range rows {
		rows[i].TeamList = byUser[rows[i].ID]
	}

	return nil
}

func (r *UserController) filters(ctx http.Context) userFilters {
	status := ctx.Request().Query("status")
	if status != "active" && status != "suspended" {
		status = "all"
	}

	pick := func(key string, allowed ...string) string {
		value := ctx.Request().Query(key)
		if slices.Contains(allowed, value) {
			return value
		}

		return ""
	}
	team, _ := strconv.ParseUint(ctx.Request().Query("team"), 10, 64)

	return userFilters{
		Query:     strings.TrimSpace(ctx.Request().Query("q")),
		Status:    status,
		Days:      support.DayRangeFrom(ctx),
		TwoFactor: pick("two_factor", "on", "off"),
		Verified:  pick("verified", "yes", "no"),
		Inactive:  pick("inactive", "30", "90", "never"),
		KYC:       pick("kyc", "none", "pending", "approved", "rejected"),
		TeamID:    uint(team),
	}
}

// where builds the filter clause; LIKE wildcards in the query are escaped (M7-1).
func (r userFilters) where() (string, []any) {
	clauses := []string{"1 = 1"}
	args := []any{}

	if r.Query != "" {
		pattern := "%" + support.EscapeLike(r.Query) + "%"
		clauses = append(clauses, `(LOWER(u.name) LIKE LOWER(?) ESCAPE '!' OR LOWER(u.email) LIKE LOWER(?) ESCAPE '!')`)
		args = append(args, pattern, pattern)
	}

	switch r.Status {
	case "active":
		clauses = append(clauses, "u.suspended_at IS NULL")
	case "suspended":
		clauses = append(clauses, "u.suspended_at IS NOT NULL")
	}

	dayClauses, dayArgs := r.Days.Clauses("u.created_at")
	clauses = append(clauses, dayClauses...)
	args = append(args, dayArgs...)

	switch r.TwoFactor {
	case "on":
		clauses = append(clauses, "u.totp_confirmed_at IS NOT NULL")
	case "off":
		clauses = append(clauses, "u.totp_confirmed_at IS NULL")
	}
	switch r.Verified {
	case "yes":
		clauses = append(clauses, "u.email_verified_at IS NOT NULL")
	case "no":
		clauses = append(clauses, "u.email_verified_at IS NULL")
	}
	switch r.Inactive {
	case "never":
		clauses = append(clauses, "u.last_login_at IS NULL")
	case "30", "90":
		days, _ := strconv.Atoi(r.Inactive)
		clauses = append(clauses, "(u.last_login_at IS NULL OR u.last_login_at < ?)")
		args = append(args, carbon.NewDateTime(carbon.Now().SubDays(days)))
	}
	// KYC filter: start from the (smaller) submissions table — each user's
	// newest row, by the (user_id, id) index — instead of a status subquery
	// per user row (≈4× faster on 100k users).
	switch r.KYC {
	case "none":
		clauses = append(clauses, "NOT EXISTS (SELECT 1 FROM kyc_submissions k WHERE k.user_id = u.id)")
	case "pending", "approved", "rejected":
		clauses = append(clauses, "u.id IN (SELECT k.user_id FROM kyc_submissions k WHERE k.status = ? AND k.id = (SELECT max(k2.id) FROM kyc_submissions k2 WHERE k2.user_id = k.user_id))")
		args = append(args, r.KYC)
	}
	if r.TeamID > 0 {
		clauses = append(clauses, "EXISTS (SELECT 1 FROM team_user tu WHERE tu.user_id = u.id AND tu.team_id = ?)")
		args = append(args, r.TeamID)
	}

	return strings.Join(clauses, " AND "), args
}

// csvSafe neutralises spreadsheet formulas in user-controlled cells (CSV injection).
func csvSafe(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}

	return value
}

// selectedTeam is the one <option> a remote team select starts with: the
// currently filtered team (the rest is fetched as the admin types).
func selectedTeam(id uint) []views.Option {
	if id == 0 {
		return nil
	}
	var team models.Team
	if err := facades.Orm().Query().Where("id", id).First(&team); err != nil || team.ID == 0 {
		return nil
	}

	return []views.Option{{Value: strconv.FormatUint(uint64(team.ID), 10), Label: team.Name}}
}
