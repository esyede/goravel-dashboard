package services

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Log appends one activity_logs row (append-only, §5). The actor is resolved
// from the session: writes during impersonation are attributed to the
// impersonating admin (I10).
func Log(ctx http.Context, action string, subjectType string, subjectID *uint, teamID *uint, props map[string]any) error {
	row := models.ActivityLog{
		Action:      action,
		SubjectType: subjectType,
		SubjectID:   subjectID,
		TeamID:      teamID,
		IP:          ctx.Request().Ip(),
		UserAgent:   ctx.Request().Header("User-Agent"),
	}

	actorType, actorID := activityActor(ctx)
	row.ActorType = actorType
	row.ActorID = actorID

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

	if id := session.Get("impersonator_admin_id"); id != nil {
		actorID := toUint(id)
		return "admin", &actorID
	}
	// A browser may hold both identities (D7): the panel acts as the admin,
	// the member app as the user.
	adminID, userID := session.Get("admin_id"), session.Get("user_id")
	if adminID != nil && (userID == nil || strings.HasPrefix(ctx.Request().Path(), "/admin")) {
		actorID := toUint(adminID)
		return "admin", &actorID
	}
	if userID != nil {
		actorID := toUint(userID)
		return "user", &actorID
	}

	return "system", nil
}

func toUint(value any) uint {
	switch typed := value.(type) {
	case uint:
		return typed
	case int:
		return uint(typed)
	case int64:
		return uint(typed)
	case float64:
		return uint(typed)
	}

	return 0
}
