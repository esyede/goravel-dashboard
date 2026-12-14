package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
)

// Failed queue jobs for the panel: what failed and why, how deep the queue
// is, and putting a job back on its queue through the framework's failer
// (what queue:retry does).

var (
	ErrFailedJobGone = errors.New("admin.failed_jobs.gone")
	// ErrFailedJobNotRetryable: the framework could not push it back (its
	// job is no longer registered, or its connection is gone).
	ErrFailedJobNotRetryable = errors.New("admin.failed_jobs.not_retryable")
)

// RetryAllBatch is how many failed jobs one "retry all" puts back.
const RetryAllBatch = 500

// FailedJob is a failed_jobs row.
type FailedJob struct {
	ID         uint
	UUID       string
	Connection string
	Queue      string
	Payload    string
	Exception  string
	FailedAt   *carbon.DateTime
}

// Name is the job's signature, from its payload.
func (r FailedJob) Name() string {
	var payload struct {
		Signature string `json:"signature"`
	}
	if json.Unmarshal([]byte(r.Payload), &payload) != nil || payload.Signature == "" {
		return "?"
	}

	return payload.Signature
}

// QueueDepth counts the jobs on the default queue.
type QueueDepth struct {
	Pending, Delayed, Reserved int64
	Oldest                     *carbon.DateTime // when the oldest waiting job was queued
}

type FailedJobService struct{}

func NewFailedJobService() *FailedJobService {
	return &FailedJobService{}
}

func failedJobsTable() string {
	return facades.Config().GetString("queue.failed.table", "failed_jobs")
}

// Find loads one failed job.
func (r *FailedJobService) Find(id uint) (*FailedJob, error) {
	var row FailedJob
	if err := facades.Orm().Query().Table(failedJobsTable()).Where("id", id).First(&row); err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, ErrFailedJobGone
	}

	return &row, nil
}

// Retry puts the job back on its queue. A lock per job keeps two retries at
// once from pushing it twice: the failer pushes before it deletes the row.
func (r *FailedJobService) Retry(job *FailedJob) error {
	lock := NewDBLock("failed_job:"+job.UUID, time.Minute)
	if !lock.Get() {
		return ErrFailedJobGone
	}
	defer lock.Release()

	found, err := facades.Queue().Failer().Get(job.Connection, job.Queue, []string{job.UUID})
	if err != nil {
		return fmt.Errorf("find failed job: %w", err)
	}
	if len(found) == 0 {
		return ErrFailedJobGone
	}
	if err := found[0].Retry(); err != nil {
		facades.Log().Warning(fmt.Sprintf("retry failed job %s: %v", job.UUID, err))
		return ErrFailedJobNotRetryable
	}

	return nil
}

// RetryAll retries the oldest failed jobs, a batch at a time: how many went
// back and how many could not. Jobs that cannot go back stay in the table,
// so it reads on past them (a few batches at most) instead of stalling on
// the same ones every time.
func (r *FailedJobService) RetryAll() (retried, skipped int, err error) {
	var after uint
	for page := 0; page < retryAllPages && retried < RetryAllBatch; page++ {
		var jobs []FailedJob
		if err := facades.Orm().Query().Table(failedJobsTable()).Where("id > ?", after).
			OrderBy("id").Limit(RetryAllBatch).Get(&jobs); err != nil {
			return retried, skipped, err
		}
		for i := range jobs {
			after = jobs[i].ID
			if retried == RetryAllBatch {
				break
			}
			switch err := r.Retry(&jobs[i]); {
			case err == nil:
				retried++
			case errors.Is(err, ErrFailedJobNotRetryable):
				skipped++
			case errors.Is(err, ErrFailedJobGone):
			default:
				return retried, skipped, err
			}
		}
		if len(jobs) < RetryAllBatch {
			break
		}
	}

	return retried, skipped, nil
}

const retryAllPages = 4

// Delete drops a failed job for good.
func (r *FailedJobService) Delete(job *FailedJob) error {
	_, err := facades.Orm().Query().Table(failedJobsTable()).Where("id", job.ID).Delete()

	return err
}

// Depth counts the jobs on the default queue; nil when it is not a
// database queue (its jobs are elsewhere).
func (r *FailedJobService) Depth() *QueueDepth {
	connection := facades.Config().GetString("queue.default")
	if facades.Config().GetString("queue.connections."+connection+".driver") != "database" {
		return nil
	}
	queue := facades.Config().GetString("queue.connections."+connection+".queue", "default")
	// A second ahead: the bound is written in whole seconds, available_at
	// may carry a fraction of the current one.
	now := carbon.NewDateTime(carbon.Now().AddSecond())
	jobs := func() orm.Query { return facades.Orm().Query().Table("jobs").Where("queue", queue) }
	var depth QueueDepth
	depth.Pending, _ = jobs().WhereNull("reserved_at").Where("available_at <= ?", now).Count()
	depth.Delayed, _ = jobs().WhereNull("reserved_at").Where("available_at > ?", now).Count()
	depth.Reserved, _ = jobs().WhereNotNull("reserved_at").Count()
	var oldest struct{ CreatedAt *carbon.DateTime }
	if err := jobs().WhereNull("reserved_at").Where("available_at <= ?", now).OrderBy("id").Select("created_at").First(&oldest); err == nil {
		depth.Oldest = oldest.CreatedAt
	}

	return &depth
}

// FailedJobSummary is the first line of an error, cut for a list.
func FailedJobSummary(exception string) string {
	line, _, _ := strings.Cut(exception, "\n")
	if runes := []rune(line); len(runes) > 160 {
		return string(runes[:160])
	}

	return line
}
