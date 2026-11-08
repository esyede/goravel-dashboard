package controllers

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
)

type ImpersonationController struct {
}

func NewImpersonationController() *ImpersonationController {
	return &ImpersonationController{}
}

// Exit restores the admin session behind an impersonation (§4.3, D9, I10, M7-3).
func (r *ImpersonationController) Exit(ctx http.Context) http.Response {
	session := ctx.Request().Session()
	if session == nil || session.Get("impersonator_admin_id") == nil {
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	if user := support.SessionUser(ctx); user != nil {
		if err := services.Log(ctx, "impersonation.stop", "user", &user.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	session.Put("admin_id", session.Get("impersonator_admin_id"))
	session.Forget("user_id")
	session.Forget("impersonator_admin_id")

	return ctx.Response().Redirect(http.StatusFound, "/admin/dashboard")
}
