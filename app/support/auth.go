package support

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/session"

	"goravel/app/models"
)

// SessionUser loads the session's member on routes without the Authenticate middleware (§4.3).
func SessionUser(ctx http.Context) *models.User {
	session := ctx.Request().Session()
	if session == nil {
		return nil
	}

	userID := session.Get("user_id")
	if userID == nil {
		return nil
	}

	var user models.User
	if err := facades.Orm().Query().Where("id", userID).FirstOrFail(&user); err != nil {
		return nil
	}

	return &user
}

// User returns the authenticated user loaded by the Authenticate middleware (§4.3).
func User(ctx http.Context) *models.User {
	if user, ok := ctx.Value("user").(*models.User); ok {
		return user
	}

	return nil
}

// Admin returns the authenticated admin loaded by the AuthenticateAdmin middleware (§4.3, M6-2).
func Admin(ctx http.Context) *models.Admin {
	if admin, ok := ctx.Value("admin").(*models.Admin); ok {
		return admin
	}

	return nil
}

// SessionAdmin loads the session's admin on routes without the AuthenticateAdmin middleware (§4.3, M6-2).
func SessionAdmin(ctx http.Context) *models.Admin {
	session := ctx.Request().Session()
	if session == nil {
		return nil
	}

	adminID := session.Get("admin_id")
	if adminID == nil {
		return nil
	}

	var admin models.Admin
	if err := facades.Orm().Query().Where("id", adminID).FirstOrFail(&admin); err != nil {
		return nil
	}

	return &admin
}

// Team returns the membership-checked team loaded by the TeamAccess middleware (§4.3).
func Team(ctx http.Context) *models.Team {
	if team, ok := ctx.Value("team").(*models.Team); ok {
		return team
	}

	return nil
}

// LoginUser starts the member session on a fresh session id (session fixation
// guard, §4.3) and drops any stale impersonation state.
func LoginUser(ctx http.Context, id uint) {
	regenerateSession(ctx)
	ctx.Request().Session().Forget("impersonator_admin_id")
	ctx.Request().Session().Put("user_id", id)
}

// LoginAdmin starts the admin session on a fresh session id. Logging in as an
// admin ends an impersonation in progress, so the panel never opens while
// acting as a user (I10).
func LoginAdmin(ctx http.Context, id uint) {
	regenerateSession(ctx)
	if ctx.Request().Session().Get("impersonator_admin_id") != nil {
		ctx.Request().Session().Forget("impersonator_admin_id")
		ctx.Request().Session().Forget("user_id")
	}
	ctx.Request().Session().Put("admin_id", id)
}

// regenerateSession swaps the session id (keeping its data) and re-sends the cookie.
func regenerateSession(ctx http.Context) {
	sess := ctx.Request().Session()
	if err := sess.Regenerate(true); err != nil {
		facades.Log().Error("regenerate session: " + err.Error())
		return
	}

	session.WriteCookie(ctx, sess)
}
