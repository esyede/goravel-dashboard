package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/http/limit"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// InvitationTTL is the invitation lifetime (I3): invitations.expiry_days on
// Settings › Features › Invitations (default 7 days).
func InvitationTTL() time.Duration {
	return time.Duration(NewSettingsService().Int(nil, "invitations.expiry_days")) * 24 * time.Hour
}

var (
	ErrInvitationNotFound      = errors.New("invitation.not_found")
	ErrInvitationExpired       = errors.New("invitation.expired")
	ErrInvitationUsed          = errors.New("invitation.used")
	ErrInvitationEmailMismatch = errors.New("invitation.email_mismatch")
	ErrInvitationPending       = errors.New("invitation.pending")
	ErrInvitationAlreadyMember = errors.New("invitation.already_member")
	ErrTeamMemberLimit         = errors.New("team.member_limit")
	ErrInvitationDailyLimit    = errors.New("invitation.daily_limit")
	ErrInvitationJoinLimit     = errors.New("invitation.join_limit")
	// ErrInvitationResent: another resend of the same invitation won the
	// race; its mail is the one that goes out.
	ErrInvitationResent = errors.New("invitation.resent")
)

// InvitationService owns the invitation rules (I3–I5).
type InvitationService struct {
}

func NewInvitationService() *InvitationService {
	return &InvitationService{}
}

// Invite creates a pending invitation and returns its raw token exactly once (I5).
func (r *InvitationService) Invite(actor *models.User, team *models.Team, email string, role string) (string, error) {
	if !Allows(AbilityManageMembers, team, actor) || !TeamAllows(nil, team, FeatureInvitations) {
		return "", ErrTeamForbidden
	}

	role = NormalizeRole(role)
	if role == "" {
		return "", ErrTeamInvalidRole
	}
	if !AllowsRole(AbilityAssignRole, team, actor, role) {
		return "", ErrTeamForbidden
	}

	email = NormalizeEmail(email)

	var invitee models.User
	if err := facades.Orm().Query().Where("email", email).First(&invitee); err != nil {
		return "", fmt.Errorf("find invitee: %w", err)
	}
	if invitee.ID != 0 && IsMember(team, &invitee) {
		return "", ErrInvitationAlreadyMember
	}

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	invitation := models.TeamInvitation{
		TeamID:    team.ID,
		Email:     email,
		Role:      role,
		TokenHash: hash,
		InvitedBy: actor.ID,
		ExpiresAt: carbon.NewDateTime(carbon.Now().AddHours(int(InvitationTTL().Hours()))),
	}

	// Checked and created under the team row lock: two invites at once can
	// neither both pass the seat cap nor invite the same address twice (I3, I4).
	limit := int64(TeamLimit(team, LimitTeamInvites))
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeam(tx, team.ID); err != nil {
			return err
		}
		pending, err := hasPendingIn(tx, team, email)
		if err != nil {
			return err
		}
		if pending {
			return ErrInvitationPending
		}
		used, err := slotsUsedIn(tx, team)
		if err != nil {
			return err
		}
		if used >= limit {
			return ErrTeamMemberLimit
		}
		if err := spendDailyInviteMail(team); err != nil {
			return err
		}
		if err := tx.Create(&invitation); err != nil {
			return fmt.Errorf("create invitation: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}

	// M11-1: existing users get the invite in their inbox too.
	if invitee, err := FindUserByEmail(email); err == nil {
		// The in-app link names the invitation by id, not by its raw
		// token (only hashes are stored, I5): it opens for the signed-in
		// invitee only.
		notify(invitee, "invite.received", map[string]string{"team": team.Name},
			map[string]any{"url": ReceivedInvitationURL(invitation.ID)})
	}

	return raw, nil
}

// Resend rotates the token (the raw value is unrecoverable, I5) and refreshes the 7-day expiry.
func (r *InvitationService) Resend(actor *models.User, team *models.Team, invitation *models.TeamInvitation) (string, error) {
	if !Allows(AbilityManageMembers, team, actor) {
		return "", ErrTeamForbidden
	}
	if invitation.TeamID != team.ID {
		return "", ErrInvitationNotFound
	}
	if invitation.AcceptedAt != nil {
		return "", ErrInvitationUsed
	}
	if !AllowsRole(AbilityAssignRole, team, actor, invitation.Role) {
		return "", ErrTeamForbidden
	}

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	// Under the team row lock, like Invite and accept: the seat count holds
	// and an invitation accepted or revoked meanwhile is not revived.
	limit := int64(TeamLimit(team, LimitTeamInvites))
	expiresAt := carbon.NewDateTime(carbon.Now().AddHours(int(InvitationTTL().Hours())))
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeam(tx, team.ID); err != nil {
			return err
		}
		// An expired invitation no longer holds a seat; reviving it must fit the cap (I4).
		// The address may have been invited again, or have joined, since (I3).
		if support.TokenExpired(invitation.ExpiresAt) {
			pending, err := hasPendingIn(tx.Where("id <> ?", invitation.ID), team, invitation.Email)
			if err != nil {
				return err
			}
			if pending {
				return ErrInvitationPending
			}
			joined, err := tx.Model(&models.TeamUser{}).Where("team_id", team.ID).
				Where("user_id IN (SELECT id FROM users WHERE email = ?)", invitation.Email).Exists()
			if err != nil {
				return err
			}
			if joined {
				return ErrInvitationAlreadyMember
			}
			used, err := slotsUsedIn(tx, team)
			if err != nil {
				return err
			}
			if used >= limit {
				return ErrTeamMemberLimit
			}
		}
		// Only from the token this request loaded: a double submit rotates
		// (and mails) once.
		result, err := tx.Table("team_invitations").
			Where("id = ? AND accepted_at IS NULL AND token_hash = ?", invitation.ID, invitation.TokenHash).
			Update(map[string]any{"token_hash": hash, "expires_at": expiresAt})
		if err != nil {
			return fmt.Errorf("resend invitation: %w", err)
		}
		if result.RowsAffected == 0 {
			var current models.TeamInvitation
			if err := tx.Where("id", invitation.ID).First(&current); err != nil || current.ID == 0 {
				return ErrInvitationNotFound
			}
			if current.AcceptedAt != nil {
				return ErrInvitationUsed
			}
			return ErrInvitationResent
		}

		return spendDailyInviteMail(team)
	})
	if err != nil {
		return "", err
	}

	invitation.TokenHash = hash
	invitation.ExpiresAt = expiresAt

	return raw, nil
}

// spendDailyInviteMail takes one of the team's invitation mails for the last
// 24 hours (limits.team_invites_per_day), so a team cannot be used to send
// spam. The size is part of the key: a changed setting starts a fresh bucket.
func spendDailyInviteMail(team *models.Team) error {
	perDay := max(NewSettingsService().Int(nil, "limits.team_invites_per_day"), 1)
	key := fmt.Sprintf("invites:team:%d:%d", perDay, team.ID)
	_, _, _, ok, err := limit.PerDay(perDay).GetStore().Take(context.Background(), key)
	if err != nil {
		return fmt.Errorf("invitation mail limit: %w", err)
	}
	if !ok {
		return ErrInvitationDailyLimit
	}

	return nil
}

// Revoke deletes a pending invitation (manage_members, §5 matrix).
func (r *InvitationService) Revoke(actor *models.User, team *models.Team, invitation *models.TeamInvitation) error {
	if !Allows(AbilityManageMembers, team, actor) {
		return ErrTeamForbidden
	}
	if invitation.TeamID != team.ID {
		return ErrInvitationNotFound
	}
	if !AllowsRole(AbilityManageMember, team, actor, invitation.Role) {
		return ErrTeamForbidden
	}

	// Expired ones too: the members page lists them with the same button.
	result, err := facades.Orm().Query().
		Where("id", invitation.ID).WhereNull("accepted_at").Where("token_hash", invitation.TokenHash).
		Delete(&models.TeamInvitation{})
	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrInvitationNotFound
	}

	return nil
}

// Decline cancels a pending invitation on the invitee's behalf; the raw join
// link is the credential (I5). The inviter hears back (M11-1).
func (r *InvitationService) Decline(raw string) (*models.TeamInvitation, error) {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&invitation); err != nil {
		return nil, fmt.Errorf("find invitation: %w", err)
	}
	if invitation.ID == 0 {
		return nil, ErrInvitationNotFound
	}

	return r.decline(&invitation)
}

// ReceivedInvitationURL is the in-app link of an invitation (no token).
func ReceivedInvitationURL(id uint) string {
	return fmt.Sprintf("/invitations/received/%d", id)
}

// Received loads an invitation addressed to user, by id (the in-app link).
func (r *InvitationService) Received(user *models.User, id uint) (*models.TeamInvitation, error) {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().Where("id", id).First(&invitation); err != nil {
		return nil, fmt.Errorf("find invitation: %w", err)
	}
	if invitation.ID == 0 {
		return nil, ErrInvitationNotFound
	}
	if user == nil || NormalizeEmail(user.Email) != NormalizeEmail(invitation.Email) {
		return nil, ErrInvitationNotFound
	}

	return &invitation, nil
}

// DeclineReceived declines an invitation addressed to the signed-in user.
func (r *InvitationService) DeclineReceived(user *models.User, id uint) (*models.TeamInvitation, error) {
	invitation, err := r.Received(user, id)
	if err != nil {
		return nil, err
	}

	return r.decline(invitation)
}

// AcceptReceived accepts an invitation addressed to the signed-in user.
func (r *InvitationService) AcceptReceived(user *models.User, id uint) (*models.Team, error) {
	invitation, err := r.Received(user, id)
	if err != nil {
		return nil, err
	}

	return r.accept(user, invitation)
}

func (r *InvitationService) decline(invitation *models.TeamInvitation) (*models.TeamInvitation, error) {
	if invitation.AcceptedAt != nil {
		return nil, ErrInvitationUsed
	}
	// A dead link is dead for declining too (I3): the inviter may still resend it.
	if support.TokenExpired(invitation.ExpiresAt) {
		return nil, ErrInvitationExpired
	}

	if err := r.dropInvitation(invitation); err != nil {
		return nil, err
	}

	return invitation, nil
}

// dropInvitation deletes one pending invitation and notifies its inviter (M11-1).
func (r *InvitationService) dropInvitation(invitation *models.TeamInvitation) error {
	result, err := facades.Orm().Query().
		Where("id", invitation.ID).WhereNull("accepted_at").
		Where("token_hash", invitation.TokenHash).Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Delete(&models.TeamInvitation{})
	if err != nil {
		return fmt.Errorf("drop invitation: %w", err)
	}
	// A concurrent accept wins: the inviter must not hear "declined" (I3).
	if result.RowsAffected == 0 {
		return ErrInvitationUsed
	}

	if inviter := userByID(invitation.InvitedBy); inviter != nil {
		var team models.Team
		if err := facades.Orm().Query().Where("id", invitation.TeamID).FirstOrFail(&team); err == nil {
			notify(inviter, "invite.declined", map[string]string{"email": invitation.Email, "team": team.Name},
				map[string]any{"url": fmt.Sprintf("/teams/%d/settings/members", team.ID)})
		}
	}

	return nil
}

// Accept joins the logged-in user to the team with the invitation's captured permissions (I3).
func (r *InvitationService) Accept(user *models.User, raw string) (*models.Team, error) {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&invitation); err != nil {
		return nil, fmt.Errorf("find invitation: %w", err)
	}
	if invitation.ID == 0 {
		return nil, ErrInvitationNotFound
	}

	return r.accept(user, &invitation)
}

func (r *InvitationService) accept(user *models.User, invitation *models.TeamInvitation) (*models.Team, error) {
	if invitation.AcceptedAt != nil {
		return nil, ErrInvitationUsed
	}
	if support.TokenExpired(invitation.ExpiresAt) {
		return nil, ErrInvitationExpired
	}
	if NormalizeEmail(user.Email) != NormalizeEmail(invitation.Email) {
		return nil, ErrInvitationEmailMismatch
	}

	var team models.Team
	if err := facades.Orm().Query().Where("id", invitation.TeamID).FirstOrFail(&team); err != nil {
		return nil, ErrInvitationNotFound
	}

	if IsMember(&team, user) {
		return nil, ErrInvitationAlreadyMember
	}

	role := NormalizeRole(invitation.Role)
	if role == "" {
		role = DefaultRole
	}

	limit := int64(TeamLimit(&team, LimitTeamInvites))
	joinLimit := int64(NewSettingsService().Int(nil, "limits.teams_joined_per_user"))
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// The team row lock serialises accepts and invites, so the seat
		// count below cannot be raced past the cap (I4). Both locks come
		// before any plain read: MySQL fixes its snapshot at the first one.
		if err := lockTeam(tx, team.ID); err != nil {
			return err
		}
		// The member's row lock serialises their accepts, so two invitations
		// accepted at once cannot pass the join limit.
		var locked models.User
		if err := tx.Where("id", user.ID).LockForUpdate().First(&locked); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if locked.ID == 0 || locked.SuspendedAt != nil || NormalizeEmail(locked.Email) != NormalizeEmail(invitation.Email) {
			return ErrInvitationEmailMismatch
		}
		if joinedTeams(tx, user) >= joinLimit {
			return ErrInvitationJoinLimit
		}
		// Claim the invitation atomically so a link can never be used twice (I3, I5).
		result, err := tx.Table("team_invitations").
			Where("id = ? AND accepted_at IS NULL AND token_hash = ? AND expires_at > ?", invitation.ID, invitation.TokenHash, carbon.NewDateTime(carbon.Now())).
			Update("accepted_at", carbon.NewDateTime(carbon.Now()))
		if err != nil {
			return fmt.Errorf("mark invitation accepted: %w", err)
		}
		if result.RowsAffected == 0 {
			return ErrInvitationUsed
		}

		seated, err := tx.Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id <> ?", team.OwnerID).Count()
		if err != nil {
			return fmt.Errorf("count members: %w", err)
		}
		if seated >= limit {
			return ErrTeamMemberLimit
		}

		// unique(team_id, user_id) turns away a second accept meanwhile.
		if err := tx.Create(&models.TeamUser{TeamID: team.ID, UserID: user.ID, Role: role}); err != nil {
			if support.UniqueViolation(err) {
				return ErrInvitationAlreadyMember
			}
			return fmt.Errorf("create membership: %w", err)
		}
		// With the membership: a failure here must not leave the member
		// joined but still looking at their old team.
		if _, err := tx.Model(&models.User{}).Where("id", user.ID).Update("current_team_id", team.ID); err != nil {
			return fmt.Errorf("set current team: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	user.CurrentTeamID = team.ID

	// M11-1 triggers: the inviter hears back, the owner sees the join.
	name := user.Name
	if name == "" {
		name = user.Email
	}
	if inviter := userByID(invitation.InvitedBy); inviter != nil {
		notify(inviter, "invite.accepted", map[string]string{"name": name, "team": team.Name},
			map[string]any{"url": fmt.Sprintf("/teams/%d/dashboard", team.ID)})
	}
	if owner := userByID(team.OwnerID); owner != nil {
		notify(owner, "member.joined", map[string]string{"name": name, "team": team.Name},
			map[string]any{"url": fmt.Sprintf("/teams/%d/settings/members", team.ID)})
	}

	return &team, nil
}

// PendingCount counts the team's invitations not accepted yet (expired
// ones included, as the members page lists them).
func (r *InvitationService) PendingCount(team *models.Team) int64 {
	total, err := facades.Orm().Query().Model(&models.TeamInvitation{}).Where("team_id", team.ID).WhereNull("accepted_at").Count()
	if err != nil {
		return 0
	}

	return total
}

// SlotsUsed counts invited seats — accepted non-owner members + live
// invitations — against TeamLimit(team, LimitTeamInvites) (I4, D24).
func (r *InvitationService) SlotsUsed(team *models.Team) int64 {
	used, err := slotsUsedIn(facades.Orm().Query(), team)
	if err != nil {
		facades.Log().Error(err.Error())
	}
	return used
}

func slotsUsedIn(tx orm.Query, team *models.Team) (int64, error) {
	members, err := tx.Model(&models.TeamUser{}).
		Where("team_id", team.ID).Where("user_id <> ?", team.OwnerID).Count()
	if err != nil {
		return 0, fmt.Errorf("count team members: %w", err)
	}

	pending, err := tx.Model(&models.TeamInvitation{}).
		Where("team_id", team.ID).
		WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Count()
	if err != nil {
		return 0, fmt.Errorf("count pending team invitations: %w", err)
	}

	return members + pending, nil
}

// hasPending reports whether a live invitation already exists for the email (I3).
func hasPendingIn(tx orm.Query, team *models.Team, email string) (bool, error) {
	total, err := tx.Model(&models.TeamInvitation{}).
		Where("team_id", team.ID).
		Where("email", email).
		WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Count()

	return total > 0, err
}

// HasPendingForEmail reports whether a live invitation waits for the email in
// any team (D3): such a user must not get a team of their own auto-created.
func (r *InvitationService) HasPendingForEmail(email string) bool {
	total, err := facades.Orm().Query().Model(&models.TeamInvitation{}).
		Where("email", NormalizeEmail(email)).
		WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Count()

	return err == nil && total > 0
}

func FindUserByEmail(email string) (*models.User, error) {
	var user models.User
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&user); err != nil {
		return nil, err
	}

	return &user, nil
}
