package services

import (
	"errors"
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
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
	ErrInvitationInOtherTeam   = errors.New("invitation.in_other_team")
	ErrInvitationHasTeam       = errors.New("invitation.has_team")
	ErrTeamMemberLimit         = errors.New("team.member_limit")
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

	if invitee, err := FindUserByEmail(email); err == nil {
		if IsMember(team, invitee) {
			return "", ErrInvitationAlreadyMember
		}
		// One team per user (D3): someone already in another team cannot join.
		if HasTeam(invitee) {
			return "", ErrInvitationInOtherTeam
		}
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
		if hasPendingIn(tx, team, email) {
			return ErrInvitationPending
		}
		if slotsUsedIn(tx, team) >= limit {
			return ErrTeamMemberLimit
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

	// An expired invitation no longer holds a seat; reviving it must fit the cap (I4).
	if support.TokenExpired(invitation.ExpiresAt) && r.SlotsUsed(team) >= int64(TeamLimit(team, LimitTeamInvites)) {
		return "", ErrTeamMemberLimit
	}

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	expiresAt := carbon.NewDateTime(carbon.Now().AddHours(int(InvitationTTL().Hours())))
	if _, err := facades.Orm().Query().Table("team_invitations").
		Where("id = ?", invitation.ID).
		Update(map[string]any{"token_hash": hash, "expires_at": expiresAt}); err != nil {
		return "", fmt.Errorf("resend invitation: %w", err)
	}

	invitation.TokenHash = hash
	invitation.ExpiresAt = expiresAt

	return raw, nil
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

	if _, err := facades.Orm().Query().
		Where("id", invitation.ID).WhereNull("accepted_at").
		Delete(&models.TeamInvitation{}); err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}

	return nil
}

// Decline cancels a pending invitation on the invitee's behalf; the raw join
// link is the credential (I5). The inviter hears back (M11-1).
func (r *InvitationService) Decline(raw string) (*models.TeamInvitation, error) {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&invitation); err != nil {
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
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&invitation); err != nil {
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

// CancelPendingForEmail voids every pending invitation for the email (D3): the
// user just became a team head and can never accept them.
func (r *InvitationService) CancelPendingForEmail(email string) {
	var invitations []models.TeamInvitation
	_ = facades.Orm().Query().
		Where("email", NormalizeEmail(email)).
		WhereNull("accepted_at").
		Get(&invitations)

	for i := range invitations {
		// Expired invites were never live for this user: remove them quietly
		// rather than telling the inviter they were declined.
		if support.TokenExpired(invitations[i].ExpiresAt) {
			if _, err := facades.Orm().Query().
				Where("id", invitations[i].ID).WhereNull("accepted_at").
				Delete(&models.TeamInvitation{}); err != nil {
				facades.Log().Error(fmt.Sprintf("cancel expired invitation: %v", err))
			}
			continue
		}
		if err := r.dropInvitation(&invitations[i]); err != nil {
			facades.Log().Error(fmt.Sprintf("cancel invitation: %v", err))
		}
	}
}

// dropInvitation deletes one pending invitation and notifies its inviter (M11-1).
func (r *InvitationService) dropInvitation(invitation *models.TeamInvitation) error {
	result, err := facades.Orm().Query().
		Where("id", invitation.ID).WhereNull("accepted_at").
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
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&invitation); err != nil {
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
	if HasTeam(user) {
		return nil, ErrInvitationHasTeam
	}

	role := NormalizeRole(invitation.Role)
	if role == "" {
		role = DefaultRole
	}

	limit := int64(TeamLimit(&team, LimitTeamInvites))
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// The team row lock serialises accepts and invites, so the seat
		// count below cannot be raced past the cap (I4).
		if err := lockTeam(tx, team.ID); err != nil {
			return err
		}
		// Claim the invitation atomically so a link can never be used twice (I3, I5).
		result, err := tx.Table("team_invitations").
			Where("id = ? AND accepted_at IS NULL", invitation.ID).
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

		// unique(team_user.user_id) rejects a concurrent second team (D3).
		if err := tx.Create(&models.TeamUser{TeamID: team.ID, UserID: user.ID, Role: role}); err != nil {
			return ErrInvitationHasTeam
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	user.CurrentTeamID = team.ID
	if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("current_team_id", team.ID); err != nil {
		return nil, fmt.Errorf("set current team: %w", err)
	}

	// Membership voids every other pending invitation (D3): they can never be
	// accepted now, so drop them and let those inviters know.
	r.CancelPendingForEmail(user.Email)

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
	return slotsUsedIn(facades.Orm().Query(), team)
}

func slotsUsedIn(tx orm.Query, team *models.Team) int64 {
	members, err := tx.Model(&models.TeamUser{}).
		Where("team_id", team.ID).Where("user_id <> ?", team.OwnerID).Count()
	if err != nil {
		members = 0
	}

	pending, err := tx.Model(&models.TeamInvitation{}).
		Where("team_id", team.ID).
		WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Count()
	if err != nil {
		pending = 0
	}

	return members + pending
}

// hasPending reports whether a live invitation already exists for the email (I3).
func hasPendingIn(tx orm.Query, team *models.Team, email string) bool {
	total, err := tx.Model(&models.TeamInvitation{}).
		Where("team_id", team.ID).
		Where("email", email).
		WhereNull("accepted_at").
		Where("expires_at > ?", carbon.NewDateTime(carbon.Now())).
		Count()

	return err == nil && total > 0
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
