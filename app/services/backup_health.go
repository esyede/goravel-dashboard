package services

import (
	"errors"
	"time"

	"github.com/goravel/framework/facades"
)

type backupHealth struct {
	ID        uint
	Outcome   string
	SuccessAt *int64
	Archive   *string
}

func (*backupHealth) TableName() string { return "backup_health" }

func recordBackupHealth(startedAt int64, result *BackupResult) error {
	values := map[string]any{"outcome": "failed"}
	if result != nil {
		values["outcome"] = "incomplete"
		if result.Missing == 0 {
			values["outcome"] = "complete"
			values["success_at"] = startedAt
			values["archive"] = result.Name
		}
	}
	var row backupHealth
	return facades.Orm().Query().UpdateOrCreate(&row, backupHealth{ID: 1}, values)
}

func (r *BackupService) HealthIssue() (string, error) {
	var state backupHealth
	if err := facades.Orm().Query().Where("id", 1).First(&state); err != nil {
		return "", err
	}
	if state.ID == 0 {
		return "no complete backup has been recorded", nil
	}
	switch state.Outcome {
	case "failed":
		return "the latest backup failed", nil
	case "incomplete":
		return "the latest backup is missing uploads", nil
	}
	maxAge := int64(max(facades.Config().GetInt("backup.max_age_hours", 30), 1))
	if state.SuccessAt == nil || *state.SuccessAt < time.Now().Unix()-maxAge*3600 {
		return "the latest complete backup is too old", nil
	}
	if state.Archive == nil {
		return "the latest complete archive is absent from the backup disk", nil
	}
	if err := r.Has(*state.Archive); errors.Is(err, ErrBackupNotFound) {
		return "the latest complete archive is absent from the backup disk", nil
	} else if err != nil {
		return "", err
	}
	return "", nil
}
