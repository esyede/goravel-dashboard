package services

import (
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// PruneResult counts the rows deleted per table.
type PruneResult map[string]int64

type PruneService struct {
}

func NewPruneService() *PruneService {
	return &PruneService{}
}

// Prune deletes rows that are no longer needed, using the retention windows
// of Settings › System › Retention (PRUNE_* environment variables win). Every step is independent and idempotent, so running it
// on several instances at once is harmless.
func (r *PruneService) Prune() (PruneResult, error) {
	result := PruneResult{}
	now := carbon.Now()
	cfg := facades.Config()
	settings := NewSettingsService()

	tokenCutoff := carbon.NewDateTime(now.Copy().SubHours(settings.Int(nil, "prune.token_grace_hours")))

	res, err := facades.Orm().Query().Where("expires_at < ?", tokenCutoff).Delete(&models.AuthToken{})
	if err != nil {
		return result, err
	}
	result["auth_tokens"] = res.RowsAffected

	res, err = facades.Orm().Query().Where("expires_at < ?", tokenCutoff).Delete(&models.AdminAuthToken{})
	if err != nil {
		return result, err
	}
	result["admin_auth_tokens"] = res.RowsAffected

	res, err = facades.Orm().Query().Where("expires_at < ?", tokenCutoff).Delete(&models.AdminMcpToken{})
	if err != nil {
		return result, err
	}
	result["admin_mcp_tokens"] = res.RowsAffected

	if days := settings.Int(nil, "prune.notifications_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		deleted, err := pruneInBatches("notifications", func(query orm.Query) orm.Query {
			return query.WhereNotNull("read_at").Where("created_at < ?", cutoff)
		})
		if err != nil {
			return result, err
		}
		result["notifications"] = deleted
	}

	if days := settings.Int(nil, "prune.activity_logs_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		deleted, err := pruneInBatches("activity_logs", func(query orm.Query) orm.Query {
			return query.Where("created_at < ?", cutoff)
		})
		if err != nil {
			return result, err
		}
		result["activity_logs"] = deleted

		deleted, err = pruneInBatches("admin_alerts", func(query orm.Query) orm.Query {
			return query.Where("created_at < ?", cutoff)
		})
		if err != nil {
			return result, err
		}
		result["admin_alerts"] = deleted
	}

	if days := settings.Int(nil, "prune.mail_logs_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		deleted, err := pruneInBatches("mail_logs", func(query orm.Query) orm.Query {
			return query.Where("created_at < ?", cutoff)
		})
		if err != nil {
			return result, err
		}
		result["mail_logs"] = deleted
	}

	if days := settings.Int(nil, "prune.payment_events_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		deleted, err := pruneInBatches("payment_events", func(query orm.Query) orm.Query {
			return query.Where("created_at < ?", cutoff)
		})
		if err != nil {
			return result, err
		}
		result["payment_events"] = deleted
	}

	if days := settings.Int(nil, "prune.failed_jobs_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		dbRes, err := facades.DB().Table(cfg.GetString("queue.failed.table", "failed_jobs")).Where("failed_at < ?", cutoff).Delete()
		if err != nil {
			return result, err
		}
		result["failed_jobs"] = dbRes.RowsAffected
	}

	// Expired named locks: dead instances' heartbeats and device-session
	// memos; a live holder keeps its row from expiring.
	dbRes, err := facades.DB().Table("locks").Where("expires_at < ?", carbon.NewDateTime(now)).Delete()
	if err != nil {
		return result, err
	}
	result["locks"] = dbRes.RowsAffected

	// A day gives an article being written time to be saved.
	deleted, err := PruneNewsImages(24 * time.Hour)
	if err != nil {
		return result, err
	}
	result["news_images"] = deleted

	return result, nil
}

// PruneBatchSize is how many rows one DELETE removes.
var PruneBatchSize = 5000

// pruneInBatches deletes the rows matched by where, oldest id first, a
// batch per statement: a first prune of a large table (millions of
// activity rows) would otherwise be one statement holding its locks, and on
// SQLite the write lock, until it ends. Each batch is bounded by the id of
// its last row, found first (MySQL takes no LIMIT in a DELETE subquery).
func pruneInBatches(table string, where func(orm.Query) orm.Query) (int64, error) {
	var total int64
	for {
		var bound []struct{ ID uint }
		if err := where(facades.Orm().Query().Table(table)).Select("id").OrderBy("id").Offset(PruneBatchSize - 1).Limit(1).Get(&bound); err != nil {
			return total, err
		}
		query := where(facades.Orm().Query().Table(table))
		if len(bound) == 1 {
			query = query.Where("id <= ?", bound[0].ID)
		}
		res, err := query.Delete()
		if err != nil {
			return total, err
		}
		total += res.RowsAffected
		if len(bound) == 0 || res.RowsAffected == 0 {
			return total, nil
		}
	}
}
