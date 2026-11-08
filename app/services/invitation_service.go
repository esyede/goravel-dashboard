package services

import (
	"errors"
	"fmt"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// InvitationTTL is the invitation lifetime (I3).
const InvitationTTL = 7 * 24 * time.Hour

var (
	ErrInvitationNotFound      = errors.New("invitation.not_found")
	ErrInvitationExpired       = errors.New("invitation.expired")
	ErrInvitationUsed          = errors.New("invitation.used")
	ErrInvitationEmailMismatch = errors.New("invitation.email_mismatch")
	ErrInvitationPending       = errors.New("invitation.pending")
	ErrInvitationAlreadyMember = errors.New("invitation.already_member")
	ErrTeamMemberLimit         = errors.New("team.member_limit")
)

// TeamMemberLimit caps accepted members + pending invitations per team (D3, I4).
const TeamMemberLimit = 5

// InvitationService owns the invitation rules (I3–I5).
type InvitationService struct {
}

func NewInvitationService() *InvitationService {
	return &InvitationService{}
}

// Invite creates a pending invitation and returns its raw token exactly once (I5).
func (r *InvitationService) Invite(actor *models.User, team *models.Team, email string, permissions Permissions) (string, error) {
	if !PermissionsFor(team, actor).Can("manage_members") {
		return "", ErrTeamForbidden
	}

	email = NormalizeEmail(email)

	if member, err := FindUserByEmail(email); err == nil && IsMember(team, member) {
		return "", ErrInvitationAlreadyMember
	}

	if r.hasPending(team, email) {
		return "", ErrInvitationPending
	}

	if r.SlotsUsed(team) >= TeamMemberLimit {
		return "", ErrTeamMemberLimit
	}

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	invitation := models.TeamInvitation{
		TeamID:      team.ID,
		Email:       email,
		Permissions: PermissionsJSON(permissions),
		TokenHash:   hash,
		InvitedBy:   actor.ID,
		ExpiresAt:   carbon.NewDateTime(carbon.Now().AddHours(int(InvitationTTL.Hours()))),
	}

	if err := facades.Orm().Query().Create(&invitation); err != nil {
		return "", fmt.Errorf("create invitation: %w", err)
	}

	// M11-1: existing users get the invite in their inbox too.
	if invitee, err := FindUserByEmail(email); err == nil {
		notify(invitee, "invite.received", map[string]string{"team": team.Name}, nil)
	}

	return raw, nil
}

// Resend rotates the token (the raw value is unrecoverable, I5) and refreshes the 7-day expiry.
func (r *InvitationService) Resend(actor *models.User, team *models.Team, invitation *models.TeamInvitation) (string, error) {
	if !PermissionsFor(team, actor).Can("manage_members") {
		return "", ErrTeamForbidden
	}
	if invitation.TeamID != team.ID {
		return "", ErrInvitationNotFound
	}
	if invitation.AcceptedAt != nil {
		return "", ErrInvitationUsed
	}

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	expiresAt := carbon.NewDateTime(carbon.Now().AddHours(int(InvitationTTL.Hours())))
	if _, err := facades.Orm().Query().Exec(
		"UPDATE team_invitations SET token_hash = ?, expires_at = ? WHERE id = ?",
		hash, expiresAt, invitation.ID,
	); err != nil {
		return "", fmt.Errorf("resend invitation: %w", err)
	}

	invitation.TokenHash = hash
	invitation.ExpiresAt = expiresAt

	return raw, nil
}

// Revoke deletes a pending invitation (manage_members, §5 matrix).
func (r *InvitationService) Revoke(actor *models.User, team *models.Team, invitation *models.TeamInvitation) error {
	if !PermissionsFor(team, actor).Can("manage_members") {
		return ErrTeamForbidden
	}
	if invitation.TeamID != team.ID {
		return ErrInvitationNotFound
	}

	if _, err := facades.Orm().Query().
		Where("id", invitation.ID).WhereNull("accepted_at").
		Delete(&models.TeamInvitation{}); err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}

	return nil
}

// Accept joins the logged-in user to the team with the invitation's captured permissions (I3).
func (r *InvitationService) Accept(user *models.User, raw string) (*models.Team, error) {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&invitation); err != nil {
		return nil, ErrInvitationNotFound
	}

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

	member := models.TeamUser{
		TeamID:      team.ID,
		UserID:      user.ID,
		Permissions: invitation.Permissions,
	}
	if err := facades.Orm().Query().Create(&member); err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}

	if _, err := facades.Orm().Query().Exec(
		"UPDATE team_invitations SET accepted_at = ? WHERE id = ?",
		carbon.NewDateTime(carbon.Now()), invitation.ID,
	); err != nil {
		return nil, fmt.Errorf("mark invitation accepted: %w", err)
	}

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

// SlotsUsed counts accepted members + pending invitations against the cap (I4).
func (r *InvitationService) SlotsUsed(team *models.Team) int64 {
	members, err := facades.Orm().Query().Model(&models.TeamUser{}).
		Where("team_id", team.ID).Count()
	if err != nil {
		members = 0
	}

	pending, err := facades.Orm().Query().Model(&models.TeamInvitation{}).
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
func (r *InvitationService) hasPending(team *models.Team, email string) bool {
	total, err := facades.Orm().Query().Model(&models.TeamInvitation{}).
		Where("team_id", team.ID).
		Where("email", email).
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
