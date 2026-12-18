package admin

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// FailedJobController is Logs › Failed jobs: queued jobs that failed for
// good, with the queue's depth.
type FailedJobController struct {
	jobs *services.FailedJobService
}

func NewFailedJobController() *FailedJobController {
	return &FailedJobController{jobs: services.NewFailedJobService()}
}

// Index lists the failed jobs, newest first.
func (r *FailedJobController) Index(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))
	table := facades.Config().GetString("queue.failed.table", "failed_jobs")

	where, args := "1 = 1", []any{}
	if query != "" {
		like := "%" + support.EscapeLike(query) + "%"
		where = "(LOWER(payload) LIKE LOWER(?) ESCAPE '!' OR LOWER(exception) LIKE LOWER(?) ESCAPE '!' OR LOWER(queue) LIKE LOWER(?) ESCAPE '!')"
		args = []any{like, like, like}
	}
	total, err := facades.Orm().Query().Table(table).Where(where, args...).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count rows", err)
	}
	failed := total
	if query != "" {
		if failed, err = facades.Orm().Query().Table(table).Count(); err != nil {
			return views.RenderFailure(ctx, "count failed jobs", err)
		}
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)

	var found []services.FailedJob
	if err := facades.Orm().Query().Table(table).Where(where, args...).OrderByDesc("id").Limit(perPage).Offset(offset).Get(&found); err != nil {
		return views.RenderFailure(ctx, "get rows", err)
	}

	data := views.FailedJobsData{
		Query: query, Failed: failed, Depth: depthView(r.jobs.Depth()),
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/failed-jobs", Query: url.Values{"q": {query}}, PerPage: perPage},
	}
	for _, job := range found {
		data.Rows = append(data.Rows, views.FailedJobRow{
			ID: job.ID, UUID: job.UUID, Name: job.Name(), Queue: job.Connection + ":" + job.Queue,
			Summary: services.FailedJobSummary(job.Exception), Error: job.Exception,
			FailedAt: support.AdminStamp(job.FailedAt, "Y-m-d H:i"),
		})
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.failed_jobs.title")
	p.Subtitle = p.T("admin.failed_jobs.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminFailedJobs(p, data))
}

func depthView(depth *services.QueueDepth) views.QueueDepthView {
	if depth == nil {
		return views.QueueDepthView{Pending: "—", Delayed: "—", Reserved: "—"}
	}

	return views.QueueDepthView{
		Pending: fmt.Sprint(depth.Pending), Delayed: fmt.Sprint(depth.Delayed), Reserved: fmt.Sprint(depth.Reserved),
		Oldest: support.AdminStamp(depth.Oldest, "Y-m-d H:i"),
	}
}

// Retry puts one failed job back on its queue.
func (r *FailedJobController) Retry(ctx http.Context) http.Response {
	back := ctx.Response().Redirect(http.StatusFound, "/admin/failed-jobs")
	job, ok := r.find(ctx)
	if !ok {
		support.FlashError(ctx, services.ErrFailedJobGone.Error())
		return back
	}
	if err := r.jobs.Retry(job); err != nil {
		if !errors.Is(err, services.ErrFailedJobGone) && !errors.Is(err, services.ErrFailedJobNotRetryable) {
			facades.Log().Error(fmt.Sprintf("retry failed job: %v", err))
			err = errors.New("app.errors.server")
		}
		support.FlashError(ctx, err.Error())
		return back
	}

	if err := services.Log(ctx, "admin.failed_job_retried", "", nil, nil, map[string]any{"job": job.Name()}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "admin.failed_jobs.retried")

	return back
}

// RetryAll puts the oldest failed jobs back on their queues, a batch at a
// time.
func (r *FailedJobController) RetryAll(ctx http.Context) http.Response {
	back := ctx.Response().Redirect(http.StatusFound, "/admin/failed-jobs")
	retried, skipped, err := r.jobs.RetryAll()
	if err != nil {
		facades.Log().Error(fmt.Sprintf("retry all failed jobs: %v", err))
	}
	if retried > 0 {
		if err := services.Log(ctx, "admin.failed_jobs_retried", "", nil, nil, map[string]any{"retried": retried, "skipped": skipped}); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	switch {
	case err != nil && retried == 0:
		support.FlashError(ctx, "app.errors.server")
	case retried == 0 && skipped == 0:
		support.FlashError(ctx, "admin.failed_jobs.none")
	case retried == 0:
		support.FlashError(ctx, "admin.failed_jobs.not_retryable")
	case skipped == 0 && err == nil:
		support.FlashSuccess(ctx, "admin.failed_jobs.retried_all")
	default:
		support.FlashSuccess(ctx, "admin.failed_jobs.retried_some")
	}

	return back
}

// Destroy drops a failed job for good.
func (r *FailedJobController) Destroy(ctx http.Context) http.Response {
	job, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err := r.jobs.Delete(job); err != nil {
		facades.Log().Error(fmt.Sprintf("delete failed job: %v", err))
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/failed-jobs")
	}

	if err := services.Log(ctx, "admin.failed_job_deleted", "", nil, nil, map[string]any{"job": job.Name()}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "admin.failed_jobs.deleted")

	return ctx.Response().Redirect(http.StatusFound, "/admin/failed-jobs")
}

func (r *FailedJobController) find(ctx http.Context) (*services.FailedJob, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("job"), 10, 64)
	if err != nil {
		return nil, false
	}
	job, err := r.jobs.Find(uint(id))

	return job, err == nil
}
