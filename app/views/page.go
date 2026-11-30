// Package views holds the Go-only UI prototype: templ components rendered on
// the server, enhanced with htmx (requests/swaps) and Alpine.js (local UI
// state). Styling mirrors the Svelte UI's shadcn tokens (resources/css/ui.css).
package views

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"strconv"
	"sync"

	"github.com/a-h/templ"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
)

// Base prefixes every prototype route so it runs next to the Svelte pages.
const Base = "/htmx"

type Crumb struct {
	Label string
	Href  string
}

type Team struct {
	ID                uint
	Name              string
	Role              string
	IsOwner           bool
	CanManageProjects bool
	CanManageSettings bool
}

// Page is everything the shell needs: who is looking, in which team and
// locale, and the one-shot flash message.
type Page struct {
	ctx          http.Context
	Title        string
	Path         string
	Locale       string
	AppName      string
	UserName     string
	UserEmail    string
	Team         *Team
	Crumbs       []Crumb
	FlashSuccess string
	FlashError   string
}

func NewPage(ctx http.Context) *Page {
	settings := services.NewSettingsService()
	locale := support.ResolveLocale(ctx, settings.String(ctx, "app.default_locale"))
	facades.Lang(ctx).SetLocale(locale)

	p := &Page{
		ctx:     ctx,
		Path:    ctx.Request().Path(),
		Locale:  locale,
		AppName: settings.String(ctx, "app.name"),
	}

	if user := support.User(ctx); user != nil {
		p.UserName, p.UserEmail = user.Name, user.Email

		if team := support.Team(ctx); team != nil {
			permissions, _ := ctx.Value("teamPermissions").(map[string]any)
			role, _ := ctx.Value("teamRole").(string)
			p.Team = &Team{
				ID:                team.ID,
				Name:              team.Name,
				Role:              role,
				IsOwner:           team.OwnerID == user.ID,
				CanManageProjects: permissions["manage_projects"] == true,
				CanManageSettings: permissions["manage_settings"] == true,
			}
		}
	}

	if session := ctx.Request().Session(); session != nil {
		if key, ok := session.Pull("flash.success").(string); ok {
			p.FlashSuccess = p.T(key)
		}
		if key, ok := session.Pull("flash.error").(string); ok {
			p.FlashError = p.T(key)
		}
	}

	return p
}

// T translates a lang key (lang/{locale}/*.json).
func (p *Page) T(key string) string {
	return facades.Lang(p.ctx).Get(key)
}

// Count picks the plural form of key for n and fills :count.
func (p *Page) Count(key string, n int) string {
	return facades.Lang(p.ctx).Choice(key, n, translation.Option{
		Replace: map[string]string{"count": strconv.Itoa(n)},
	})
}

// TeamURL builds a prototype URL inside the current team.
func (p *Page) TeamURL(path string) string {
	return fmt.Sprintf("%s/teams/%d%s", Base, p.Team.ID, path)
}

// SvelteURL is the same team page in the Svelte UI.
func (p *Page) SvelteURL(path string) string {
	return fmt.Sprintf("/teams/%d%s", p.Team.ID, path)
}

func (p *Page) CanWriteProjects() bool {
	return p.Team != nil && (p.Team.IsOwner || p.Team.CanManageProjects)
}

func (p *Page) DisplayName() string {
	if p.UserName != "" {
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
	var buf bytes.Buffer
	if err := component.Render(ctx, &buf); err != nil {
		facades.Log().Errorf("render view: %v", err)
		return ctx.Response().String(http.StatusInternalServerError, "Internal Server Error")
	}

	return ctx.Response().Data(status, "text/html; charset=utf-8", buf.Bytes())
}

// Redirect sends the browser to path: an htmx request follows it without a
// full reload (HX-Location), a plain request gets a normal 303.
func Redirect(ctx http.Context, path string) http.Response {
	if IsHtmx(ctx) {
		ctx.Response().Header("HX-Location", path)
		return ctx.Response().String(http.StatusOK, "")
	}

	return ctx.Response().Redirect(http.StatusSeeOther, path)
}

// Component is a renderable templ component.
type Component = templ.Component

var assetVersions sync.Map

// AssetURL appends a content hash to a public/ui asset URL so a rebuilt file
// gets a new URL (browsers never keep a stale stylesheet).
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
