// Package views renders the server-side UI: templ components on the AdminLTE
// Lite template (public/ui/vendor), enhanced with htmx (requests and swaps)
// and Alpine.js (local UI state). No Node.js toolchain is involved.
package views

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/a-h/templ"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

// Component is a renderable templ component.
type Component = templ.Component

type Crumb struct {
	Label string
	Href  string
}

type Team struct {
	ID                uint
	Name              string
	Role              string
	IsOwner           bool
	CanManageSettings bool
	// Allows: capabilities this team is entitled to (D24; feature switch
	// included). Read it through Page.TeamAllows.
	Allows map[string]bool
	// AppsAvailable: the team may switch at least one application on;
	// Apps are the ones working for it now (the sidebar's Apps group).
	AppsAvailable bool
	Apps          []services.AppSpec
}

// TeamChoice is one entry of the header team menu.
type TeamChoice struct {
	ID      uint
	Name    string
	Current bool
}

// NotificationItem is one entry of the header bell.
type NotificationItem struct {
	ID    uint
	Title string
	Body  string
	URL   string
	Read  bool
}

// Page is everything a layout needs: who is looking, where, in which locale,
// which features are on, and the one-shot flash message.
type Page struct {
	ctx      http.Context
	lang     translation.Translator // one per page: ~1k lookups per render
	Title    string
	Subtitle string
	// DocTitle overrides Title in the browser tab (the header shows Title).
	DocTitle string
	Path     string
	Locale   string
	// LocaleLocked: the app is locked to its default language
	// (app.lock_locale); no language switcher or choice is shown.
	LocaleLocked bool
	// Zone is the display timezone (the member's own, else the app's):
	// dates on the page and "today" in the date pickers are in it.
	Zone *time.Location
	// TimezoneLocked: every member reads the app's zone
	// (app.lock_timezone); their own zone cannot be picked.
	TimezoneLocked bool
	AppName        string
	CSRF           string
	Crumbs         []Crumb
	FlashSuccess   string
	FlashError     string
	Features       map[string]bool
	// Errors are per-field validation messages flashed by a redirect.
	Errors map[string]string
	// One-shot secrets shown once after a redirect (2FA setup, codes, links).
	RecoveryCodes []string
	TwoFactorQR   string
	TwoFactorKey  string
	InviteLink    string
	APIToken      string

	// Member area.
	UserName      string
	UserEmail     string
	UserTwoFactor bool // 2FA is on for this user (and the feature is on)
	KYCMaxMB      int  // per-photo upload limit (kyc.max_upload_mb)
	Team          *Team
	// MyTeams are the member's teams by name (the header team menu) and
	// CanCreateTeam whether they may start another (limits.teams_per_user).
	MyTeams       []TeamChoice
	CanCreateTeam bool
	Onboarded     bool
	Unread        int64
	KYCPending    int64  // admin: submissions waiting for review (sidebar badge)
	KYCStatus     string // member: none | pending | approved | rejected ("" while KYC is off)
	Notifications []NotificationItem

	// Impersonator is the admin's name while an admin views as this user.
	Impersonator string

	// Admin panel.
	IsAdmin          bool
	AdminMFAEnforced bool
	AdminAccessRole  string
	AdminName        string
	AdminEmail       string
}

func newPage(ctx http.Context) *Page {
	settings := services.NewSettingsService()
	locale := services.VisitorLocale(ctx)
	_, isLocked := services.LockedLocale(ctx)
	lang := facades.Lang(ctx)
	lang.SetLocale(locale)

	p := &Page{
		ctx:            ctx,
		lang:           lang,
		Path:           ctx.Request().Path(),
		Locale:         locale,
		LocaleLocked:   isLocked,
		Zone:           support.Zone(ctx),
		TimezoneLocked: support.TimezoneLocked(),
		AppName:        settings.String(ctx, "app.name"),
		Features:       services.FeatureStates(ctx),
	}
	p.Features["two_factor"] = services.TwoFactorEnabled(ctx)

	if session := ctx.Request().Session(); session != nil {
		p.CSRF = session.Token()
		if key, ok := session.Pull("flash.success").(string); ok {
			p.FlashSuccess = p.T(key)
		}
		if key, ok := session.Pull("flash.error").(string); ok {
			p.FlashError = key
			if support.IsLangKey(key) {
				p.FlashError = p.T(key)
			}
		}
		p.Errors = map[string]string{}
		if values, ok := session.Pull("errors").(map[string]any); ok {
			for field, message := range values {
				p.Errors[field] = p.T(fmt.Sprint(message))
			}
		}
		switch codes := session.Pull("flash.recovery_codes").(type) {
		case []string:
			p.RecoveryCodes = codes
		case []any:
			for _, code := range codes {
				p.RecoveryCodes = append(p.RecoveryCodes, fmt.Sprint(code))
			}
		}
		if setup, ok := session.Pull("flash.two_factor_setup").(map[string]any); ok {
			p.TwoFactorQR, _ = setup["qr"].(string)
			p.TwoFactorKey, _ = setup["secret"].(string)
		}
		if link, ok := session.Pull("flash.invite_link").(string); ok {
			p.InviteLink = link
		}
		if token, ok := session.Pull("flash.api_token").(string); ok {
			p.APIToken = token
		}
	}

	return p
}

// NewPage builds the member-area page context.
func NewPage(ctx http.Context) *Page {
	p := newPage(ctx)

	user := support.User(ctx)
	if user == nil {
		// Outside the Authenticate middleware (fallback 404, errors).
		user = support.SessionUser(ctx)
	}
	if user == nil {
		return p
	}

	p.UserName, p.UserEmail = user.Name, user.Email
	p.UserTwoFactor = user.TOTPConfirmedAt != nil
	if p.UserTwoFactor {
		// Enrolled accounts keep their 2FA page (to disable it or renew
		// recovery codes) after the feature is switched off.
		p.Features["two_factor"] = true
	}

	if session := ctx.Request().Session(); session != nil {
		if adminID := session.Get(support.ImpersonatorKey); adminID != nil {
			var admin models.Admin
			if err := facades.Orm().Query().Where("id", adminID).FirstOrFail(&admin); err == nil {
				p.Impersonator = admin.Name
				if p.Impersonator == "" {
					p.Impersonator = admin.Email
				}
			}
		}
	}

	team := support.Team(ctx)
	permissions, _ := ctx.Value("teamPermissions").(map[string]any)
	role, _ := ctx.Value("teamRole").(string)
	if team == nil {
		// Pages outside /teams/{team} (profile, notifications, 2FA) show
		// the member's current team in the shell (D6).
		team, role = services.TeamAndRoleOf(user)
		if team != nil {
			permissions = services.RolePermissions(role).Map()
		}
	}
	if team != nil {
		p.Team = &Team{
			ID:                team.ID,
			Name:              team.Name,
			Role:              role,
			IsOwner:           team.OwnerID == user.ID,
			CanManageSettings: permissions["manage_settings"] == true,
			Allows:            services.TeamAllowances(ctx, team),
		}
		p.Team.AppsAvailable, p.Team.Apps = teamApps(ctx, team)
	}

	p.Onboarded = user.Name != "" && user.TermsAcceptedAt != nil
	if p.Onboarded {
		teams, err := services.ListTeamsOf(user)
		owned := 0
		for _, own := range teams {
			if own.OwnerID == user.ID {
				owned++
			}
			p.MyTeams = append(p.MyTeams, TeamChoice{ID: own.ID, Name: own.Name, Current: p.Team != nil && p.Team.ID == own.ID})
		}
		p.CanCreateTeam = err == nil && services.UnderTeamLimit(ctx, owned)
	}

	if p.Feature(services.FeatureKYC) {
		p.KYCStatus = services.NewKYCService().Status(user)
		p.KYCMaxMB = services.NewSettingsService().Int(ctx, "kyc.max_upload_mb")
	}

	if p.Feature(services.FeatureNotifications) {
		var latest []models.Notification
		latest, p.Unread = support.NotificationBell(user, 5)
		for _, row := range latest {
			data := support.NotificationData(row.Data)
			url, _ := data["url"].(string)
			if url == "" {
				url = "/notifications"
			}
			p.Notifications = append(p.Notifications, NotificationItem{ID: row.ID, Title: row.Title, Body: row.Body, URL: url, Read: row.ReadAt != nil})
		}
	}

	return p
}

// NewBarePage is the page context of a fragment (locale and translations
// only): no user shell, bell or team lookups.
func NewBarePage(ctx http.Context) *Page {
	return newPage(ctx)
}

// NewAdminPage builds the admin-panel page context.
func NewAdminPage(ctx http.Context) *Page {
	p := newPage(ctx)
	p.IsAdmin = true
	admin := support.Admin(ctx)
	if admin == nil {
		admin = support.SessionAdmin(ctx)
	}
	if admin != nil {
		p.AdminName, p.AdminEmail = admin.Name, admin.Email
		p.AdminAccessRole = admin.AccessRole
		p.AdminMFAEnforced = facades.Config().GetBool("app.admin_require_mfa")
		if services.AdminMFARequired(ctx) {
			p.Features["two_factor"] = true
		}
		if admin.TOTPConfirmedAt != nil {
			p.Features["two_factor"] = true // see NewPage
		}
	}
	if p.Feature(services.FeatureKYC) {
		p.KYCPending, _ = facades.Orm().Query().Model(&models.KycSubmission{}).Where("status", models.KYCPending).Count()
	}

	return p
}

// perPage is the request's table page size (?per_page=).
func (p *Page) perPage() int {
	if p.ctx == nil {
		return support.DefaultPerPage
	}

	return support.PerPage(p.ctx)
}

// T translates a lang key (lang/{locale}/*.json).
func (p *Page) T(key string) string {
	return p.translator().Get(key)
}

func (p *Page) translator() translation.Translator {
	if p.lang == nil {
		p.lang = facades.Lang(p.ctx)
	}

	return p.lang
}

// Tf translates a key and fills its :placeholders.
func (p *Page) Tf(key string, replace map[string]string) string {
	return p.translator().Get(key, translation.Option{Replace: replace})
}

// Count picks the plural form of key for n and fills :count.
func (p *Page) Count(key string, n int) string {
	return p.translator().Choice(key, n, translation.Option{
		Replace: map[string]string{"count": strconv.Itoa(n)},
	})
}

// Feature reports whether an admin-switchable feature is on.
func (p *Page) Feature(key string) bool {
	return p.Features[key]
}

// TeamAllows reports whether the current team may use a capability
// (invitations, api): the feature is on and the team is entitled to it.
func (p *Page) TeamAllows(key string) bool {
	return p.Team != nil && p.Team.Allows[key]
}

// TeamURL builds a URL inside the current team.
func (p *Page) TeamURL(path string) string {
	return fmt.Sprintf("/teams/%d%s", p.Team.ID, path)
}

// Active reports whether the current path is href or below it.
func (p *Page) Active(href string) bool {
	return p.Path == href || strings.HasPrefix(p.Path, strings.TrimSuffix(href, "/")+"/")
}

func (p *Page) DisplayName() string {
	switch {
	case p.IsAdmin && p.AdminName != "":
		return p.AdminName
	case p.IsAdmin:
		return p.AdminEmail
	case p.UserName != "":
		return p.UserName
	}

	return p.UserEmail
}

func (p *Page) RoleLabel() string {
	if p.Team == nil {
		return p.AppName
	}
	if p.Team.IsOwner {
		return p.T("ui.roles.owner")
	}

	return p.T("ui.roles." + p.Team.Role)
}

// IsHtmx reports whether the request came from htmx (partial swap allowed).
func IsHtmx(ctx http.Context) bool {
	return ctx.Request().Header("HX-Request") == "true"
}

// Render writes a component as an HTML response.
func Render(ctx http.Context, status int, component templ.Component) http.Response {
	// Sized from a running average of recent pages: one allocation instead
	// of the buffer doubling its way up to ~40 KB on every render. (Not
	// pooled: the response is written after the handler returns.)
	var buf bytes.Buffer
	buf.Grow(int(renderSizeHint.Load()))
	if err := component.Render(ctx, &buf); err != nil {
		facades.Log().Errorf("render view: %v", err)
		return ctx.Response().String(http.StatusInternalServerError, "Internal Server Error")
	}
	hint := renderSizeHint.Load()
	renderSizeHint.Store((hint*7 + int64(buf.Len())) / 8)

	return ctx.Response().Data(status, "text/html; charset=utf-8", buf.Bytes())
}

// renderSizeHint is the running average size of a rendered page.
var renderSizeHint = func() *atomic.Int64 {
	hint := new(atomic.Int64)
	hint.Store(16 << 10)
	return hint
}()

// Redirect sends the browser to path: an htmx request follows it without a
// full reload (HX-Location), a plain request gets a 302 like every other
// controller.
func Redirect(ctx http.Context, path string) http.Response {
	if IsHtmx(ctx) {
		ctx.Response().Header("HX-Location", path)
		return ctx.Response().String(http.StatusOK, "")
	}

	return ctx.Response().Redirect(http.StatusFound, path)
}

var assetVersions sync.Map

// AssetURL appends a content hash to a public/ui asset URL so a changed file
// gets a new URL (browsers never keep a stale script or stylesheet).
func AssetURL(path string) string {
	if version, ok := assetVersions.Load(path); ok {
		return path + "?v=" + version.(string)
	}

	raw, err := fs.ReadFile(support.Assets, "public"+path)
	if err != nil {
		return path
	}

	sum := sha256.Sum256(raw)
	version := hex.EncodeToString(sum[:])[:12]
	assetVersions.Store(path, version)

	return path + "?v=" + version
}

// ImmutableImage answers an image whose URL changes with its content (a
// versioned file name), so browsers may keep it for a year.
func ImmutableImage(ctx http.Context, data []byte, mime string) http.Response {
	return ctx.Response().
		Header("Cache-Control", "private, max-age=31536000, immutable").
		Header("X-Content-Type-Options", "nosniff").
		Data(http.StatusOK, mime, data)
}

// MemberErrorPage renders a 403/404 inside the member shell.
func MemberErrorPage(ctx http.Context, status int) http.Response {
	return RenderError(ctx, status)
}

// RenderError renders the branded error page in the right layout: the admin
// panel shell for a signed-in admin under /admin, the member shell for a
// signed-in, onboarded member, the guest card otherwise (always for 503).
func RenderError(ctx http.Context, status int) http.Response {
	var p *Page
	var page templ.Component
	switch {
	case status == http.StatusServiceUnavailable:
	case strings.HasPrefix(ctx.Request().Path(), "/admin") && (support.Admin(ctx) != nil || support.SessionAdmin(ctx) != nil):
		p = NewAdminPage(ctx)
	default:
		if user := support.SessionUser(ctx); user != nil && user.TermsAcceptedAt != nil {
			p = NewPage(ctx)
		}
	}

	if p != nil {
		page = ShellError(p, status)
	} else {
		p = newPage(ctx)
		page = GuestError(p, status)
	}
	title, _ := errorKeys(status)
	p.Title = p.T(title)

	return Render(ctx, status, page)
}

// RenderFailure logs a failed read and renders the 500 page, so a list
// never shows up empty or short because the database did not answer.
func RenderFailure(ctx http.Context, what string, err error) http.Response {
	facades.Log().Error(fmt.Sprintf("%s %s: %s: %v", ctx.Request().Method(), ctx.Request().Path(), what, err))

	return RenderError(ctx, http.StatusInternalServerError)
}

// TimeZone is the page's display timezone (the app's when the page was not
// built from a request).
func (p *Page) TimeZone() *time.Location {
	if p.Zone == nil {
		return support.AppZone()
	}

	return p.Zone
}

// teamApps: whether the team may switch any application on, and the ones
// it has switched on (one query for the team's choices).
func teamApps(ctx http.Context, team *models.Team) (bool, []services.AppSpec) {
	available := services.AvailableApps(ctx, team)
	if len(available) == 0 {
		return false, nil
	}
	on := services.SwitchedOnApps(team)
	var enabled []services.AppSpec
	for _, app := range available {
		if slices.Contains(on, app.Key) {
			enabled = append(enabled, app)
		}
	}

	return true, enabled
}
