package support

import (
	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/queue"
	"github.com/goravel/framework/queue/models"
	"github.com/goravel/framework/support/carbon"
)

// queueDatabase is the framework's database queue with its own Pop. In
// Goravel v1.19.0 the driver looks for expired reservations with
// Where("reserved_at", "<=", time), which facades.DB compiles to
// reserved_at IN ('<=', time): PostgreSQL rejects the query, so no job ever
// runs, and elsewhere the jobs of a dead worker are never handed out again.
// Drop this file and set "driver": "database" in config/queue.go once
// TestFrameworkDatabaseQueueIsStillBroken fails.
type queueDatabase struct {
	*queue.Database
	connection string
}

// QueueDatabase makes the driver of a queue connection (its "via").
func QueueDatabase(connection string) (contractsqueue.Driver, error) {
	driver, err := queue.NewDatabase(queue.NewConfig(facades.Config()), facades.DB(),
		facades.Queue().JobStorer(), facades.App().GetJson(), connection)
	if err != nil {
		return nil, err
	}

	return &queueDatabase{Database: driver, connection: connection}, nil
}

// Pop reserves the next job that is due, or whose reservation is older than
// the connection's retry_after. The claim is one UPDATE by id that only
// succeeds while attempts, which every reservation raises, is unchanged. The
// framework's SELECT ... FOR UPDATE locks the whole queue instead, and on
// MySQL that deadlocks with the DELETE of finished jobs, which then run again.
func (r *queueDatabase) Pop(name string) (contractsqueue.ReservedJob, error) {
	key := "queue.connections." + r.connection
	database := facades.DB().Connection(facades.Config().GetString(key + ".connection"))
	retryAfter := facades.Config().GetInt(key+".retry_after", 60)

	// Losing a claim means another worker took that job: look for the next.
	for {
		var job models.Job
		if err := database.Table("jobs").Where("queue", name).
			Where("((reserved_at IS NULL AND available_at <= ?) OR reserved_at <= ?)", carbon.Now(), carbon.Now().SubSeconds(retryAfter)).
			OrderBy("id").First(&job); err != nil {
			return nil, err
		}
		if job.ID == 0 {
			return nil, errors.QueueDriverNoJobFound.Args(name)
		}

		seen := job.Attempts
		job.Increment()
		job.Touch()
		claimed, err := database.Table("jobs").Where("id", job.ID).Where("attempts", seen).
			Update(map[string]any{"attempts": job.Attempts, "reserved_at": job.ReservedAt})
		if err != nil {
			return nil, err
		}
		if claimed.RowsAffected == 1 {
			return queue.NewDatabaseReservedJob(&job, database, facades.Queue().JobStorer(), facades.App().GetJson(), "jobs")
		}
	}
}
