package services

import (
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
)

// StaleJobAfter is how long a database-queue job may stay reserved before
// it is handed out again. A mail job takes at most about 6 minutes (5
// attempts of up to a minute each, plus their backoff), so a reservation
// this old belongs to a worker that died with the job in hand (SIGKILL,
// crash, a lost host).
const StaleJobAfter = 15 * time.Minute

// ReleaseStaleJobs makes jobs reserved before olderThan available again.
// The framework's database queue never picks a reserved job up again (its
// retry of expired reservations is a TODO), so without this a job whose
// worker died would sit in the table forever and never reach failed_jobs.
func ReleaseStaleJobs(olderThan time.Duration) (int64, error) {
	result, err := facades.Orm().Query().Table("jobs").
		WhereNotNull("reserved_at").
		Where("reserved_at <= ?", carbon.NewDateTime(carbon.Now().SubSeconds(int(olderThan.Seconds())))).
		Update(map[string]any{"reserved_at": nil})
	if err != nil {
		return 0, err
	}

	return result.RowsAffected, nil
}
