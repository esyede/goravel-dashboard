package services

import (
	"encoding/json"
	"fmt"
	"strings"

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
	row := models.ActivityLog{
		Action:      action,
		Category:    models.ActivityCategory(action),
		SubjectType: subjectType,
		SubjectID:   subjectID,
		TeamID:      teamID,
		IP:          support.Truncate(support.ClientIP(ctx), 45),
		UserAgent:   support.Truncate(ctx.Request().Header("User-Agent"), 255), // varchar(255)
		ActorType:   actorType,
		ActorID:     actorID,
	}

	if len(props) > 0 {
		encoded, err := json.Marshal(props)
		if err != nil {
			return fmt.Errorf("marshal activity properties: %w", err)
		}
		row.Properties = models.JSON(encoded)
	}

	if err := facades.Orm().Query().Create(&row); err != nil {
		return fmt.Errorf("create activity log: %w", err)
	}

	return nil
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
