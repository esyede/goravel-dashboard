package support

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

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
