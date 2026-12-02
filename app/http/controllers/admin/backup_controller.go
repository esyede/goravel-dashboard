package admin

import (
	"errors"
	"fmt"
	"os"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type BackupController struct {
	backups *services.BackupService
}

func NewBackupController() *BackupController {
	return &BackupController{
		backups: services.NewBackupService(),
	}
}

// Index lists the archives on the backup disk with the latest outcome.
func (r *BackupController) Index(ctx http.Context) http.Response {
	settings := services.NewSettingsService()
	data := views.BackupsData{
		Disk: services.BackupDiskName(), Keep: settings.Int(ctx, "backup.keep"), Running: r.backups.Running(),
		Schedule: facades.Config().GetString("backup.schedule"),
	}
	backups, err := r.backups.List()
	if err != nil {
		facades.Log().Error(fmt.Sprintf("list backups: %v", err))
		data.ListError = true
	}
	for _, backup := range backups {
		data.Rows = append(data.Rows, views.BackupRow{Name: backup.Name, Size: backup.Size, CreatedAt: backup.CreatedAt.Format("2006-01-02 15:04:05")})
	}
	if last := r.backups.Last(); last != nil && last.Error != "" {
		data.LastError, data.LastAt = last.Error, last.At.Format("2006-01-02 15:04:05")
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.backups.title")
	p.Subtitle = p.T("admin.backups.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminBackups(p, data))
}

// Store starts a backup in the background ("Back up now").
func (r *BackupController) Store(ctx http.Context) http.Response {
	if err := r.backups.Start(); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/admin/backups")
	}
	r.log(ctx, "admin.backup_started", "")
	support.FlashSuccess(ctx, "admin.backups.started")

	return ctx.Response().Redirect(http.StatusFound, "/admin/backups")
}

// Download streams a local archive, or redirects to a short-lived URL of
// the bucket for other disks.
func (r *BackupController) Download(ctx http.Context) http.Response {
	name := ctx.Request().Route("backup")
	path, url, err := r.backups.Locate(name)
	if err != nil {
		if !errors.Is(err, services.ErrBackupNotFound) {
			facades.Log().Error(fmt.Sprintf("locate backup: %v", err))
		}
		return views.RenderError(ctx, http.StatusNotFound)
	}
	r.log(ctx, "admin.backup_downloaded", name)
	if url != "" {
		return ctx.Response().Redirect(http.StatusFound, url)
	}

	file, err := os.Open(path)
	if err != nil {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return ctx.Response().
		Header("Content-Type", "application/gzip").
		Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name)).
		Header("Cache-Control", "no-store").
		Stream(http.StatusOK, func(w http.StreamWriter) error {
			defer file.Close()
			buf := make([]byte, 64*1024)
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

// Destroy deletes one archive.
func (r *BackupController) Destroy(ctx http.Context) http.Response {
	name := ctx.Request().Route("backup")
	if err := r.backups.Delete(name); err != nil {
		if errors.Is(err, services.ErrBackupNotFound) {
			return views.RenderError(ctx, http.StatusNotFound)
		}
		facades.Log().Error(fmt.Sprintf("delete backup: %v", err))
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/backups")
	}
	r.log(ctx, "admin.backup_deleted", name)
	support.FlashSuccess(ctx, "admin.backups.deleted")

	return ctx.Response().Redirect(http.StatusFound, "/admin/backups")
}

func (r *BackupController) log(ctx http.Context, action, name string) {
	props := map[string]any{"disk": services.BackupDiskName()}
	if name != "" {
		props["file"] = name
	}
	if err := services.Log(ctx, action, "", nil, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
}
