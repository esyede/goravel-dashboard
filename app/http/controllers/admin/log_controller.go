package admin

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type LogController struct {
	logs *services.LogFileService
}

func NewLogController() *LogController {
	return &LogController{
		logs: services.NewLogFileService(),
	}
}

// Index lists storage/logs/*.log (I11, M8-3).
func (r *LogController) Index(ctx http.Context) http.Response {
	query := ctx.Request().Query("q")

	perPage, _ := strconv.Atoi(ctx.Request().Query("per_page"))
	if !slices.Contains([]int{25, 50, 100}, perPage) {
		perPage = 25
	}
	pageNumber, _ := strconv.Atoi(ctx.Request().Query("page"))

	window := r.window(ctx)
	data := views.LogsData{Files: r.files(ctx), Query: query, PerPage: perPage, Limit: logSearchLimit, Window: window}
	if query != "" {
		page, _ := r.logs.SearchAll(query, window, logSearchLimit, pageNumber, perPage)
		data.Matches = &page
	}

	return views.Render(ctx, http.StatusOK, views.AdminLogs(r.page(ctx, ""), data))
}

// logSearchLimit caps "search all files" results.
const logSearchLimit = 300

// files lists the log files for the viewer's sidebar; never nil.
func (r *LogController) files(ctx http.Context) []services.LogFile {
	files, err := r.logs.List()
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return []services.LogFile{}
	}

	return files
}

// Show renders the viewer for one file: a page of parsed entries, newest
// first, optionally filtered by level groups and a literal search (I11).
func (r *LogController) Show(ctx http.Context) http.Response {
	name := ctx.Request().Route("file")
	query := ctx.Request().Query("q")

	levels := []string{}
	for _, level := range strings.Split(ctx.Request().Query("levels"), ",") {
		if slices.Contains(services.LogLevelGroups, level) {
			levels = append(levels, level)
		}
	}
	perPage, _ := strconv.Atoi(ctx.Request().Query("per_page"))
	if !slices.Contains([]int{25, 50, 100}, perPage) {
		perPage = 25
	}
	pageNumber, _ := strconv.Atoi(ctx.Request().Query("page"))

	window := r.window(ctx)
	page, err := r.logs.Entries(name, services.LogPageQuery{Page: pageNumber, PerPage: perPage, Query: query, Levels: levels, Window: window})
	if err != nil {
		return r.notFound(ctx)
	}

	return views.Render(ctx, http.StatusOK, views.AdminLogs(r.page(ctx, name), views.LogsData{
		Files: r.files(ctx), File: name, Query: query, PerPage: perPage, Levels: levels, Entries: &page, Window: window,
	}))
}

// Download streams the file as an attachment (I11, M8-3).
func (r *LogController) Download(ctx http.Context) http.Response {
	name := ctx.Request().Route("file")

	path, err := r.logs.Path(name)
	if err != nil {
		return r.notFound(ctx)
	}

	file, err := os.Open(path)
	if err != nil {
		return r.notFound(ctx)
	}

	return ctx.Response().
		Header("Content-Type", "text/plain; charset=utf-8").
		Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name)).
		Stream(http.StatusOK, func(w http.StreamWriter) error {
			defer file.Close()
			buf := make([]byte, 32*1024)
			for {
				n, err := file.Read(buf)
				if n > 0 {
					if _, werr := w.Write(buf[:n]); werr != nil {
						return werr
					}
				}
				if err != nil {
					return nil
				}
			}
		})
}

// Destroy deletes a log file and records it (M8-1, M8-3).
func (r *LogController) Destroy(ctx http.Context) http.Response {
	name := ctx.Request().Route("file")

	if err := r.logs.Delete(name); err != nil {
		if errors.Is(err, services.ErrLogFileNotFound) {
			return r.notFound(ctx)
		}
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/logs")
	}

	if err := services.Log(ctx, "admin.log_file_deleted", "", nil, nil, map[string]any{"file": name}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.logs.deleted")
	return ctx.Response().Redirect(http.StatusFound, "/admin/logs")
}

// DestroyMany deletes several log files at once ("Delete multiple").
// Names failing the I11 whitelist are skipped, never resolved.
func (r *LogController) DestroyMany(ctx http.Context) http.Response {
	deleted := 0
	for _, name := range ctx.Request().InputArray("files") {
		if err := r.logs.Delete(name); err != nil {
			continue
		}
		deleted++
		if err := services.Log(ctx, "admin.log_file_deleted", "", nil, nil, map[string]any{"file": name}); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	if deleted == 0 {
		support.FlashError(ctx, "admin.logs.not_found")
	} else {
		support.FlashSuccess(ctx, "admin.logs.deleted_many")
	}

	return ctx.Response().Redirect(http.StatusFound, "/admin/logs")
}

// notFound answers with the branded 404 page (I11).
func (r *LogController) notFound(ctx http.Context) http.Response {
	return views.RenderError(ctx, http.StatusNotFound)
}

func (r *LogController) page(ctx http.Context, file string) *views.Page {
	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.logs.title")
	p.Subtitle = p.T("admin.logs.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.logs_group"), Href: "/admin/activity-logs"}, {Label: p.Title, Href: "/admin/logs"}}
	if file != "" {
		p.Crumbs = append(p.Crumbs, views.Crumb{Label: file})
	}

	return p
}

// window reads the time filters: ?from=&to= days and ?hour_from=&hour_to=
// hours ("00"–"23"; anything else is ignored).
func (r *LogController) window(ctx http.Context) services.LogWindow {
	days := support.DayRangeFrom(ctx)
	hour := func(key string) string {
		value := ctx.Request().Query(key)
		if n, err := strconv.Atoi(value); err == nil && len(value) == 2 && n >= 0 && n <= 23 {
			return value
		}

		return ""
	}

	return services.LogWindow{From: days.From, To: days.To, HourFrom: hour("hour_from"), HourTo: hour("hour_to")}
}
