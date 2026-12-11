package controllers

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type InvitationController struct {
	invitations *services.InvitationService
}

func NewInvitationController() *InvitationController {
	return &InvitationController{
		invitations: services.NewInvitationService(),
	}
}

// Show renders the invitation landing page; after login the invitee comes
// back here and accepts with the button (M3-2).
func (r *InvitationController) Show(ctx http.Context) http.Response {
	token := ctx.Request().Route("token")

	invitation := r.findByToken(token)
	if invitation == nil {
		support.FlashError(ctx, "invitation.not_found")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}
	if invitation.AcceptedAt != nil {
		support.FlashError(ctx, "invitation.used")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}
	if support.TokenExpired(invitation.ExpiresAt) {
		support.FlashError(ctx, "invitation.expired")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	var team models.Team
	if err := facades.Orm().Query().Where("id", invitation.TeamID).FirstOrFail(&team); err != nil {
		support.FlashError(ctx, "invitation.not_found")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	user := support.SessionUser(ctx)
	if user == nil {
		// Route intent: the magic link returns here and accepts right after login (M3-2).
		ctx.Request().Session().Put("login.intent", "/invitations/"+token)
		return r.render(ctx, invitation, &team, nil, false)
	}

	mismatch := services.NormalizeEmail(user.Email) != services.NormalizeEmail(invitation.Email)
	// Back from the login: the page asks again. Joining a team is a
	// state change, so it only happens on the Accept button (POST) —
	// never because a link was opened.
	if intent, _ := ctx.Request().Session().Get("login.intent").(string); intent == "/invitations/"+token {
		ctx.Request().Session().Forget("login.intent")
	}

	return r.render(ctx, invitation, &team, user, mismatch)
}

// Accept joins the logged-in user to the team (§6, I3).
func (r *InvitationController) Accept(ctx http.Context) http.Response {
	token := ctx.Request().Route("token")

	invitation := r.findByToken(token)
	if invitation == nil {
		support.FlashError(ctx, "invitation.not_found")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	var team models.Team
	if err := facades.Orm().Query().Where("id", invitation.TeamID).FirstOrFail(&team); err != nil {
		support.FlashError(ctx, "invitation.not_found")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	return r.accept(ctx, token, &team, support.User(ctx))
}

func (r *InvitationController) accept(ctx http.Context, token string, team *models.Team, user *models.User) http.Response {
	if _, err := r.invitations.Accept(user, token); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/invitations/"+token)
	}

	return r.accepted(ctx, team)
}

func (r *InvitationController) accepted(ctx http.Context, team *models.Team) http.Response {
	if err := services.Log(ctx, "invite.accept", "team", &team.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "invitation.accepted")
	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/dashboard", team.ID))
}

// Decline cancels the invitation on the invitee's behalf (D3). A logged-in
// invitee without a team becomes a head user right away; guests are sent to
// register and get their team at onboarding.
func (r *InvitationController) Decline(ctx http.Context) http.Response {
	token := ctx.Request().Route("token")

	invitation, err := r.invitations.Decline(token)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	return r.declined(ctx, invitation, "/invitations/"+token)
}

func (r *InvitationController) declined(ctx http.Context, invitation *models.TeamInvitation, intentPath string) http.Response {
	if err := services.Log(ctx, "invite.decline", "team", &invitation.TeamID, &invitation.TeamID, map[string]any{"email": invitation.Email}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	// A dead link must never auto-accept after the next login (M3-2).
	if session := ctx.Request().Session(); session != nil {
		if intent, _ := session.Get("login.intent").(string); intent == intentPath {
			session.Forget("login.intent")
		}
	}

	support.FlashSuccess(ctx, "invitation.declined")

	if user := support.SessionUser(ctx); user != nil {
		// Only the invitee themselves becomes a head user here; someone else
		// holding a forwarded link (or a suspended account) does not.
		if user.SuspendedAt == nil && services.NormalizeEmail(user.Email) == services.NormalizeEmail(invitation.Email) {
			if _, err := services.NewTeamService().AutoCreateTeam(user); err != nil {
				facades.Log().Error(fmt.Sprintf("auto-create team: %v", err))
			}
		}
		return ctx.Response().Redirect(http.StatusFound, "/dashboard")
	}

	return ctx.Response().Redirect(http.StatusFound, "/login")
}

// ShowReceived is the in-app link of an invitation (from the notification):
// by id, for the signed-in invitee only — no token is stored for it.
func (r *InvitationController) ShowReceived(ctx http.Context) http.Response {
	user := support.User(ctx)
	invitation, err := r.invitations.Received(user, uint(ctx.Request().RouteInt("invitation")))
	if err != nil {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}
	if invitation.AcceptedAt != nil {
		support.FlashError(ctx, "invitation.used")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}
	if support.TokenExpired(invitation.ExpiresAt) {
		support.FlashError(ctx, "invitation.expired")
		return ctx.Response().Redirect(http.StatusFound, "/")
	}
	var team models.Team
	if err := facades.Orm().Query().Where("id", invitation.TeamID).FirstOrFail(&team); err != nil {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}

	return r.renderAt(ctx, services.ReceivedInvitationURL(invitation.ID), invitation, &team, user, false)
}

// AcceptReceived accepts the signed-in invitee's invitation by id.
func (r *InvitationController) AcceptReceived(ctx http.Context) http.Response {
	id := ctx.Request().RouteInt("invitation")
	team, err := r.invitations.AcceptReceived(support.User(ctx), uint(id))
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, services.ReceivedInvitationURL(uint(id)))
	}

	return r.accepted(ctx, team)
}

// DeclineReceived declines the signed-in invitee's invitation by id.
func (r *InvitationController) DeclineReceived(ctx http.Context) http.Response {
	id := uint(ctx.Request().RouteInt("invitation"))
	invitation, err := r.invitations.DeclineReceived(support.User(ctx), id)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	return r.declined(ctx, invitation, services.ReceivedInvitationURL(id))
}

// Store invites an email to the team with captured permissions (§6, I3–I5).
func (r *InvitationController) Store(ctx http.Context) http.Response {
	team := support.Team(ctx)
	membersPath := fmt.Sprintf("/teams/%d/settings/members", team.ID)
	validator, err := ctx.Request().Validate(map[string]any{
		"email": "required|email",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	actor := support.User(ctx)
	email := services.NormalizeEmail(ctx.Request().Input("email"))
	role := ctx.Request().Input("role", services.DefaultRole)

	raw, err := r.invitations.Invite(actor, team, email, role)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	if err := services.Log(ctx, "invite.create", "team", &team.ID, &team.ID, map[string]any{"email": email, "role": services.NormalizeRole(role)}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	link := invitationLink(raw)
	if err := r.sendInviteMail(actor, team, email, link); err != nil {
		facades.Log().Error(fmt.Sprintf("send invitation mail: %v", err))
	}

	support.FlashSuccess(ctx, "invitation.sent")
	support.FlashInviteLink(ctx, link)

	return ctx.Response().Redirect(http.StatusFound, membersPath)
}

// Resend rotates the token and emails a fresh join link (§6, I5).
func (r *InvitationController) Resend(ctx http.Context) http.Response {
	team := support.Team(ctx)
	membersPath := fmt.Sprintf("/teams/%d/settings/members", team.ID)
	invitation := r.findInTeam(ctx, team)

	if invitation == nil {
		support.FlashError(ctx, "invitation.not_found")
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	raw, err := r.invitations.Resend(support.User(ctx), team, invitation)
	if errors.Is(err, services.ErrInvitationResent) {
		support.FlashSuccess(ctx, "invitation.resent")
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	if err := r.sendInviteMail(support.User(ctx), team, invitation.Email, invitationLink(raw)); err != nil {
		facades.Log().Error(fmt.Sprintf("send invitation mail: %v", err))
	}

	support.FlashSuccess(ctx, "invitation.resent")
	return ctx.Response().Redirect(http.StatusFound, membersPath)
}

// Destroy revokes a pending invitation (§6, manage_members).
func (r *InvitationController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	membersPath := fmt.Sprintf("/teams/%d/settings/members", team.ID)
	invitation := r.findInTeam(ctx, team)

	if invitation == nil {
		support.FlashError(ctx, "invitation.not_found")
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	if err := r.invitations.Revoke(support.User(ctx), team, invitation); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	if err := services.Log(ctx, "invite.revoke", "team", &team.ID, &team.ID, map[string]any{"email": invitation.Email}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "invitation.revoked")
	return ctx.Response().Redirect(http.StatusFound, membersPath)
}

// render draws the landing page: team, invited email and granted permissions (M3-2).
func (r *InvitationController) render(ctx http.Context, invitation *models.TeamInvitation, team *models.Team, viewer *models.User, mismatch bool) http.Response {
	return r.renderAt(ctx, "/invitations/"+ctx.Request().Route("token"), invitation, team, viewer, mismatch)
}

func (r *InvitationController) renderAt(ctx http.Context, base string, invitation *models.TeamInvitation, team *models.Team, viewer *models.User, mismatch bool) http.Response {
	viewerEmail := ""
	alreadyMember, joinLimit := false, false
	if viewer != nil {
		viewerEmail = viewer.Email
		alreadyMember = !mismatch && services.IsMember(team, viewer)
		joinLimit = !mismatch && !alreadyMember && !services.CanJoinTeam(viewer)
	}

	p := views.NewPage(ctx)
	p.Title = p.Tf("invitation.show.title", map[string]string{"team": team.Name})

	return views.Render(ctx, http.StatusOK, views.InvitationShow(p, views.InvitationView{
		Base: base, TeamID: team.ID, TeamName: team.Name, Email: invitation.Email, Role: invitation.Role,
		Mismatch: mismatch, AlreadyMember: alreadyMember, JoinLimit: joinLimit, ViewerEmail: viewerEmail,
		SignupOpen: viewer == nil && services.NewSettingsService().Bool(ctx, "auth.signup_enabled"),
	}))
}

func (r *InvitationController) findByToken(raw string) *models.TeamInvitation {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&invitation); err != nil {
		return nil
	}

	return &invitation
}

// findInTeam resolves {invitation} inside the URL-resolved team only (§4.1).
func (r *InvitationController) findInTeam(ctx http.Context, team *models.Team) *models.TeamInvitation {
	var invitation models.TeamInvitation
	if err := facades.Orm().Query().
		Where("id", ctx.Request().Route("invitation")).
		Where("team_id", team.ID).
		FirstOrFail(&invitation); err != nil {
		return nil
	}

	return &invitation
}

// invitationLink is the single raw join link (I5).
func invitationLink(raw string) string {
	return support.Link("/invitations/", raw)
}

// sendInviteMail sends the invite mail through the template engine (§4.5, M10-2).
func (r *InvitationController) sendInviteMail(actor *models.User, team *models.Team, email, link string) error {
	locale := "en"
	if user, err := services.FindUserByEmail(email); err == nil && user.Locale != "" {
		locale = user.Locale
	} else if actor.Locale != "" {
		locale = actor.Locale
	}

	return services.NewMailService().Send("invite.member", locale, email, map[string]string{
		"team":  team.Name,
		"email": email,
		"link":  link,
	})
}
