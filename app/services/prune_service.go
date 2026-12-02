package services

import (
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

	if days := settings.Int(nil, "prune.notifications_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		res, err = facades.Orm().Query().WhereNotNull("read_at").Where("created_at < ?", cutoff).Delete(&models.Notification{})
		if err != nil {
			return result, err
		}
		result["notifications"] = res.RowsAffected
	}

	if days := settings.Int(nil, "prune.activity_logs_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		res, err = facades.Orm().Query().Where("created_at < ?", cutoff).Delete(&models.ActivityLog{})
		if err != nil {
			return result, err
		}
		result["activity_logs"] = res.RowsAffected
	}

	if days := settings.Int(nil, "prune.failed_jobs_days"); days > 0 {
		cutoff := carbon.NewDateTime(now.Copy().SubDays(days))
		dbRes, err := facades.DB().Table(cfg.GetString("queue.failed.table", "failed_jobs")).Where("failed_at < ?", cutoff).Delete()
		if err != nil {
			return result, err
		}
		result["failed_jobs"] = dbRes.RowsAffected
	}

	return result, nil
}
