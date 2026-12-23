package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// ErrUserOwnsTeams blocks deletion while the user is a team head user (I9).
var ErrUserOwnsTeams = errors.New("admin.users.delete_owns_teams")

// ErrUserGone: another request deleted the account first; its mail and
// audit row are the ones that count.
var ErrUserGone = errors.New("admin.users.gone")

type UserService struct {
}

func NewUserService() *UserService {
	return &UserService{}
}

// Update applies an admin edit (M7-2). A direct email change sets
// email_verified_at immediately (I6 exception: an admin action is trusted).
func (r *UserService) Update(user *models.User, name, email, locale string) error {
	email = NormalizeEmail(email)

	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var current models.User
		if err := tx.Where("id", user.ID).LockForUpdate().FirstOrFail(&current); err != nil {
			return err
		}
		fields := map[string]any{"name": strings.TrimSpace(name), "locale": locale}
		emailChanged := email != current.Email
		if emailChanged {
			fields["email"] = email
			fields["email_verified_at"] = carbon.NewDateTime(carbon.Now())
		}
		if _, err := tx.Model(&models.User{}).Where("id", current.ID).Update(fields); err != nil {
			if support.UniqueViolation(err) {
				return ErrEmailTaken
			}
			return fmt.Errorf("update user: %w", err)
		}
		if emailChanged {
			if err := revokePendingAuthLinks(tx, current.ID); err != nil {
				return err
			}
			user.EmailVerifiedAt = fields["email_verified_at"].(*carbon.DateTime)
		}
		return nil
	})
	if err == nil {
		user.Name, user.Email, user.Locale = strings.TrimSpace(name), email, locale
	}
	return err
}

// Suspend blocks the account immediately and revokes outstanding tokens (I9).
func (r *UserService) Suspend(user *models.User) error {
	user.SuspendedAt = carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("suspended_at", user.SuspendedAt); err != nil {
		return fmt.Errorf("suspend user: %w", err)
	}

	if _, err := facades.Orm().Query().Where("email", user.Email).WhereNull("used_at").Delete(&models.AuthToken{}); err != nil {
		return fmt.Errorf("revoke tokens on suspend: %w", err)
	}

	return nil
}

// Unsuspend clears the suspension block.
func (r *UserService) Unsuspend(user *models.User) error {
	user.SuspendedAt = nil
	if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("suspended_at", nil); err != nil {
		return fmt.Errorf("unsuspend user: %w", err)
	}

	return nil
}

// Delete hard-deletes the user with cascades (I9) and anonymizes their
// activity rows to keep the audit trail intact (I17).
func (r *UserService) Delete(user *models.User) error {
	// One transaction for every row: a failure leaves the account whole
	// (not half-anonymised). KYC files go only after the commit.
	kyc := NewKYCService()
	var files []string
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// Team creation locks the owner's row too, so the owned-teams check
		// cannot miss a team created meanwhile.
		var locked models.User
		if err := tx.Where("id", user.ID).LockForUpdate().First(&locked); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if locked.ID == 0 {
			return ErrUserGone
		}
		owns, err := tx.Model(&models.Team{}).Where("owner_id", user.ID).Count()
		if err != nil {
			return fmt.Errorf("count owned teams: %w", err)
		}
		if owns > 0 {
			return ErrUserOwnsTeams
		}
		if err := r.anonymizeActivity(tx, user); err != nil {
			return err
		}

		// KYC documents are identity data; the files outlive the rows otherwise.
		if files, err = kyc.deleteRows(tx, user); err != nil {
			return err
		}

		// Invitations carry the email address — personal data that must not
		// survive (I17). The locked row's address: an email change confirmed
		// since the request began moved them to the new one.
		if _, err := tx.Where("email", locked.Email).Delete(&models.TeamInvitation{}); err != nil {
			return fmt.Errorf("delete invitations: %w", err)
		}

		// Their own reminders would have no one left to go to.
		if _, err := tx.Where("user_id", user.ID).Where("audience", AudienceMe).Delete(&models.Reminder{}); err != nil {
			return fmt.Errorf("delete reminders: %w", err)
		}

		if _, err := tx.Where("id", user.ID).Delete(&models.User{}); err != nil {
			return fmt.Errorf("delete user: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}
	for _, name := range files {
		kyc.removeFile(name)
	}

	return nil
}

// Export assembles the JSON data bundle of the user's own data (I17, D15).
func (r *UserService) Export(user *models.User) (map[string]any, error) {
	// Times are written in the member's own display timezone.
	zone := support.MemberZone(user.Timezone)
	var memberships []models.TeamUser
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").Get(&memberships); err != nil {
		return nil, fmt.Errorf("export memberships: %w", err)
	}

	teamIDs := make([]uint, 0, len(memberships))
	for _, membership := range memberships {
		teamIDs = append(teamIDs, membership.TeamID)
	}
	teams := map[uint]models.Team{}
	if len(teamIDs) > 0 {
		var rows []models.Team
		if err := facades.Orm().Query().WhereIn("id", toAny(teamIDs)).Get(&rows); err != nil {
			return nil, fmt.Errorf("export teams: %w", err)
		}
		for _, team := range rows {
			teams[team.ID] = team
		}
	}

	memberRows := make([]map[string]any, 0, len(memberships))
	for _, membership := range memberships {
		team, ok := teams[membership.TeamID]
		if !ok {
			continue // deleted since the memberships were read
		}

		memberRows = append(memberRows, map[string]any{
			"team_id":   membership.TeamID,
			"team_name": team.Name,
			"role":      membership.Role,
			"joined_at": support.ExportTime(zone, membership.CreatedAt),
		})
	}

	var invitations []models.TeamInvitation
	if err := facades.Orm().Query().Where("email", user.Email).OrderByDesc("id").Get(&invitations); err != nil {
		return nil, fmt.Errorf("export invitations: %w", err)
	}

	inviteRows := make([]map[string]any, 0, len(invitations))
	for _, invitation := range invitations {
		inviteRows = append(inviteRows, map[string]any{
			"team_id":     invitation.TeamID,
			"email":       invitation.Email,
			"role":        invitation.Role,
			"invited_by":  invitation.InvitedBy,
			"expires_at":  support.ExportTime(zone, invitation.ExpiresAt),
			"accepted_at": support.ExportTime(zone, invitation.AcceptedAt),
			"created_at":  support.ExportTime(zone, invitation.CreatedAt),
		})
	}

	var notifications []models.Notification
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").Get(&notifications); err != nil {
		return nil, fmt.Errorf("export notifications: %w", err)
	}

	notificationRows := make([]map[string]any, 0, len(notifications))
	for _, notification := range notifications {
		notificationRows = append(notificationRows, map[string]any{
			"id":         notification.ID,
			"type":       notification.Type,
			"title":      notification.Title,
			"body":       notification.Body,
			"data":       rawJSON(notification.Data),
			"read_at":    support.ExportTime(zone, notification.ReadAt),
			"created_at": support.ExportTime(zone, notification.CreatedAt),
		})
	}

	var tokens []models.ApiToken
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").Get(&tokens); err != nil {
		return nil, fmt.Errorf("export api tokens: %w", err)
	}

	// Metadata only — the hash never leaves the database (I5, I17).
	tokenRows := make([]map[string]any, 0, len(tokens))
	for _, token := range tokens {
		tokenRows = append(tokenRows, map[string]any{
			"id":           token.ID,
			"team_id":      token.TeamID,
			"name":         token.Name,
			"last_used_at": support.ExportTime(zone, token.LastUsedAt),
			"expires_at":   support.ExportTime(zone, token.ExpiresAt),
			"revoked_at":   support.ExportTime(zone, token.RevokedAt),
			"created_at":   support.ExportTime(zone, token.CreatedAt),
		})
	}

	// Metadata only, like the tokens: the public key stays in the database.
	passkeyRows := make([]map[string]any, 0)
	for _, passkey := range NewPasskeyService().List(user) {
		passkeyRows = append(passkeyRows, map[string]any{
			"id":           passkey.ID,
			"name":         passkey.Name,
			"last_used_at": support.ExportTime(zone, passkey.LastUsedAt),
			"created_at":   support.ExportTime(zone, passkey.CreatedAt),
		})
	}

	var activity []models.ActivityLog
	if err := facades.Orm().Query().Where("actor_type", "user").Where("actor_id", user.ID).OrderByDesc("id").Get(&activity); err != nil {
		return nil, fmt.Errorf("export activity rows: %w", err)
	}

	activityRows := make([]map[string]any, 0, len(activity))
	for _, row := range activity {
		activityRows = append(activityRows, map[string]any{
			"id":           row.ID,
			"action":       row.Action,
			"subject_type": row.SubjectType,
			"subject_id":   row.SubjectID,
			"team_id":      row.TeamID,
			"properties":   rawJSON(row.Properties),
			"ip":           row.IP,
			"user_agent":   row.UserAgent,
			"created_at":   support.ExportTime(zone, row.CreatedAt),
		})
	}

	apps, err := exportAppRows(user, zone)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"profile": map[string]any{
			"id":                user.ID,
			"name":              user.Name,
			"email":             user.Email,
			"locale":            user.Locale,
			"timezone":          zone.String(),
			"current_team_id":   user.CurrentTeamID,
			"email_verified_at": support.ExportTime(zone, user.EmailVerifiedAt),
			"last_login_at":     support.ExportTime(zone, user.LastLoginAt),
			"created_at":        support.ExportTime(zone, user.CreatedAt),
			"updated_at":        support.ExportTime(zone, user.UpdatedAt),
		},
		"consents":      map[string]any{"terms_accepted_at": support.ExportTime(zone, user.TermsAcceptedAt)},
		"kyc":           NewKYCService().ExportRows(user),
		"memberships":   memberRows,
		"invitations":   inviteRows,
		"notifications": notificationRows,
		"api_tokens":    tokenRows,
		"passkeys":      passkeyRows,
		"activity_logs": activityRows,
		"notes":         apps["notes"],
		"tasks":         apps["tasks"],
		"reminders":     apps["reminders"],
	}, nil
}

// exportAppRows are the user's rows in the team apps: the notes they
// wrote, the tasks they created or were given and the reminders they set.
func exportAppRows(user *models.User, zone *time.Location) (map[string][]map[string]any, error) {
	var notes []models.Note
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").Get(&notes); err != nil {
		return nil, fmt.Errorf("export notes: %w", err)
	}
	var tasks []models.Task
	if err := facades.Orm().Query().Where("created_by = ? OR assignee_id = ?", user.ID, user.ID).OrderByDesc("id").Get(&tasks); err != nil {
		return nil, fmt.Errorf("export tasks: %w", err)
	}
	var reminders []models.Reminder
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").Get(&reminders); err != nil {
		return nil, fmt.Errorf("export reminders: %w", err)
	}

	out := map[string][]map[string]any{"notes": {}, "tasks": {}, "reminders": {}}
	for _, note := range notes {
		out["notes"] = append(out["notes"], map[string]any{
			"id": note.ID, "team_id": note.TeamID, "title": note.Title, "body": note.Body,
			"created_at": support.ExportTime(zone, note.CreatedAt), "updated_at": support.ExportTime(zone, note.UpdatedAt),
		})
	}
	for _, task := range tasks {
		out["tasks"] = append(out["tasks"], map[string]any{
			"id": task.ID, "team_id": task.TeamID, "title": task.Title, "description": task.Description, "priority": task.Priority,
			"created_by_me": task.CreatedBy != nil && *task.CreatedBy == user.ID, "assigned_to_me": task.AssigneeID != nil && *task.AssigneeID == user.ID,
			"due_on": task.DueOn, "completed_at": support.ExportTime(zone, task.CompletedAt), "created_at": support.ExportTime(zone, task.CreatedAt),
		})
	}
	for _, reminder := range reminders {
		out["reminders"] = append(out["reminders"], map[string]any{
			"id": reminder.ID, "team_id": reminder.TeamID, "title": reminder.Title, "note": reminder.Note, "audience": reminder.Audience,
			"frequency": reminder.Frequency, "next_run_at": support.ExportTime(zone, reminder.NextRunAt), "created_at": support.ExportTime(zone, reminder.CreatedAt),
		})
	}

	return out, nil
}

// rawJSON keeps a models.JSON column embedded as JSON in the export bundle.
func rawJSON(raw models.JSON) json.RawMessage {
	if raw == "" {
		return json.RawMessage("null")
	}

	return json.RawMessage(raw)
}

// anonymizeActivity strips the deleted user from their activity rows (I17).
func (r *UserService) anonymizeActivity(tx orm.Query, user *models.User) error {
	var logs []models.ActivityLog
	if err := tx.Table("activity_logs").
		Select("id", "properties").
		Where("actor_id = ? AND actor_type = 'user'", user.ID).
		Get(&logs); err != nil {
		return fmt.Errorf("load activity rows: %w", err)
	}

	// One UPDATE per distinct result and batch of ids, not per row: most
	// rows share their properties (none at all, typically).
	groups := map[models.JSON][]any{}
	for _, log := range logs {
		properties := anonymizedProperties(log.Properties)
		groups[properties] = append(groups[properties], log.ID)
	}
	const batch = 500
	for properties, ids := range groups {
		for chunk := range slices.Chunk(ids, batch) {
			if _, err := tx.Table("activity_logs").WhereIn("id", chunk).Update(map[string]any{
				"actor_id":   nil,
				"actor_type": "system",
				"properties": properties,
			}); err != nil {
				return fmt.Errorf("anonymize activity rows: %w", err)
			}
		}
	}

	return nil
}

// anonymizedProperties merges the anonymized flag into a properties document.
func anonymizedProperties(properties models.JSON) models.JSON {
	doc := map[string]any{}
	if properties != "" {
		_ = json.Unmarshal([]byte(properties), &doc)
	}
	doc["anonymized"] = true

	raw, err := json.Marshal(doc)
	if err != nil {
		return models.JSON(`{"anonymized": true}`)
	}

	return models.JSON(raw)
}
