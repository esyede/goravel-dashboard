package controllers

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type InvitationController struct {
	invitations *services.InvitationService
}

func NewInvitationController() *InvitationController {
	return &InvitationController{
		invitations: services.NewInvitationService(),
	}
}

// Show renders the invitation landing page (guest) or accepts right after login (M3-2).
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
	intent, _ := ctx.Request().Session().Get("login.intent").(string)

	if !mismatch && intent == "/invitations/"+token {
		ctx.Request().Session().Forget("login.intent")
		return r.accept(ctx, token, &team, user)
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
		support.FlashError(ctx, err.Error())
		return ctx.Response().Redirect(http.StatusFound, "/invitations/"+token)
	}

	if err := services.Log(ctx, "invite.accept", "team", &team.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "invitation.accepted")
	return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/dashboard", team.ID))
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
	permissions := services.Permissions{
		ManageProjects: ctx.Request().InputBool("manage_projects"),
		ManageMembers:  ctx.Request().InputBool("manage_members"),
		ManageSettings: ctx.Request().InputBool("manage_settings"),
	}

	raw, err := r.invitations.Invite(actor, team, email, permissions)
	if err != nil {
		support.FlashError(ctx, err.Error())
		return ctx.Response().Redirect(http.StatusFound, membersPath)
	}

	if err := services.Log(ctx, "invite.create", "team", &team.ID, &team.ID, map[string]any{"email": email}); err != nil {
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
	if err != nil {
		support.FlashError(ctx, err.Error())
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
		support.FlashError(ctx, err.Error())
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
	viewerEmail := ""
	if viewer != nil {
		viewerEmail = viewer.Email
	}

	return app.NewInertiaResponse(ctx, "invitations/show", inertia.Props{
		"invitation": map[string]any{
			"token":       ctx.Request().Route("token"),
			"teamName":    team.Name,
			"email":       invitation.Email,
			"permissions": services.ParsePermissions(invitation.Permissions).Map(),
			"mismatch":    mismatch,
			"viewerEmail": viewerEmail,
		},
	})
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
