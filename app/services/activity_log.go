package services

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/spf13/cast"

	"goravel/app/models"
	"goravel/app/support"
)

// Log appends one activity_logs row (append-only, §5). The actor is resolved
// from the session: writes during impersonation are attributed to the
// impersonating admin (I10).
func Log(ctx http.Context, action string, subjectType string, subjectID *uint, teamID *uint, props map[string]any) error {
	actorType, actorID := activityActor(ctx)

	return LogAs(ctx, actorType, actorID, action, subjectType, subjectID, teamID, props)
}

// LogAs is Log with a given actor, for an account the session does not
// hold yet (a sign-in still at its 2FA challenge).
func LogAs(ctx http.Context, actorType string, actorID *uint, action string, subjectType string, subjectID *uint, teamID *uint, props map[string]any) error {
	entry := newAuditEntry(ctx, actorType, actorID, action, subjectType, subjectID, teamID, props)
	err := entry.Record(facades.Orm().Query())
	entry.Emit()

	return err
}

// Audit writes an action's activity_logs row through the action's own
// transaction, so the change and its audit row commit or roll back together.
type Audit func(tx orm.Query) error

// AuditEntry is one activity_logs row about to be written with an action.
type AuditEntry struct {
	row      models.ActivityLog
	props    map[string]any
	recorded bool
}

// NewAudit is Log for an action that runs in a transaction: pass Record to
// the action, then Emit once it has committed.
func NewAudit(ctx http.Context, action string, subjectType string, subjectID *uint, teamID *uint, props map[string]any) *AuditEntry {
	actorType, actorID := activityActor(ctx)

	return newAuditEntry(ctx, actorType, actorID, action, subjectType, subjectID, teamID, props)
}

func newAuditEntry(ctx http.Context, actorType string, actorID *uint, action string, subjectType string, subjectID *uint, teamID *uint, props map[string]any) *AuditEntry {
	return &AuditEntry{props: props, row: models.ActivityLog{
		Action:      action,
		Category:    models.ActivityCategory(action),
		SubjectType: subjectType,
		SubjectID:   subjectID,
		TeamID:      teamID,
		IP:          support.Truncate(support.ClientIP(ctx), 45),
		UserAgent:   support.Truncate(ctx.Request().Header("User-Agent"), 255), // varchar(255)
		ActorType:   actorType,
		ActorID:     actorID,
	}}
}

// Record writes the row through tx.
func (e *AuditEntry) Record(tx orm.Query) error {
	if len(e.props) > 0 {
		encoded, err := json.Marshal(e.props)
		if err != nil {
			return fmt.Errorf("marshal activity properties: %w", err)
		}
		e.row.Properties = models.JSON(encoded)
	}
	if err := tx.Create(&e.row); err != nil {
		return fmt.Errorf("create activity log: %w", err)
	}
	e.recorded = true

	return nil
}

// Emit sends the entry to the remote audit collector when that is on.
func (e *AuditEntry) Emit() {
	if !facades.Config().GetBool("app.audit_log_export") {
		return
	}
	row := e.row
	var activityID *uint
	if e.recorded {
		activityID = &row.ID
	}
	event := map[string]any{
		"action": row.Action, "actor_type": row.ActorType, "actor_id": row.ActorID, "team_id": row.TeamID,
		"subject_type": row.SubjectType, "subject_id": row.SubjectID, "activity_id": activityID,
	}
	switch row.Action {
	case "admin.backup_downloaded", "admin.backup_deleted":
		event["archive"] = e.props["file"]
	case "admin.kyc_file_viewed":
		event["file_kind"] = e.props["file"]
	}
	emitAuditEvent(event)
}

func LogBackupRestored(snapshotAt time.Time) {
	if facades.Config().GetBool("app.audit_log_export") {
		emitAuditEvent(map[string]any{
			"action": "backup.restored", "actor_type": "console", "snapshot_at": snapshotAt.UTC(),
		})
	}
}

func LogOperatorAccessChange(action string, id uint, role string) {
	if facades.Config().GetBool("app.audit_log_export") {
		emitAuditEvent(map[string]any{
			"action": action, "actor_type": "console", "subject_type": "admin",
			"subject_id": id, "access_role": role,
		})
	}
}

func emitAuditEvent(event map[string]any) {
	event["occurred_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	if encoded, err := json.Marshal(event); err == nil {
		facades.Log().Info("audit.event " + string(encoded))
	}
}

// activityActor derives the acting account from the session (§4.3, I10).
func activityActor(ctx http.Context) (string, *uint) {
	session := ctx.Request().Session()
	if session == nil {
		return "system", nil
	}

	if id := session.Get(support.ImpersonatorKey); id != nil {
		actorID := cast.ToUint(id)
		return "admin", &actorID
	}
	// A browser may hold both identities (D7): the panel acts as the admin,
	// the member app as the user.
	adminID, isAdmin := support.GuardID(ctx, support.AdminGuard)
	userID, isUser := support.GuardID(ctx, support.UserGuard)
	if isAdmin && (!isUser || strings.HasPrefix(ctx.Request().Path(), "/admin")) {
		return "admin", &adminID
	}
	if isUser {
		return "user", &userID
	}

	return "system", nil
}
