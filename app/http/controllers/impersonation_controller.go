package controllers

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/spf13/cast"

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
	if session == nil || session.Get(support.ImpersonatorKey) == nil {
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	if user := support.SessionUser(ctx); user != nil {
		if err := services.Log(ctx, "impersonation.stop", "user", &user.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	adminID := cast.ToUint(session.Pull(support.ImpersonatorKey))
	support.LogoutGuard(ctx, support.UserGuard)
	support.LoginAdmin(ctx, adminID)

	return ctx.Response().Redirect(http.StatusFound, "/admin/dashboard")
}
