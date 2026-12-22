package middleware

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	goravelsession "github.com/goravel/framework/session"
	"github.com/spf13/cast"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type impersonationAudit struct {
}

// ImpersonationAudit logs every write performed while impersonating (I10, M7-3).
func ImpersonationAudit() http.Middleware {
	return &impersonationAudit{}
}

func (r *impersonationAudit) Signature() string {
	return "impersonation_audit"
}

func (r *impersonationAudit) Handle(ctx http.Context) {
	session := ctx.Request().Session()
	if session != nil && session.Get(support.ImpersonatorKey) != nil {
		var admin models.Admin
		id := cast.ToUint(session.Get(support.ImpersonatorKey))
		err := facades.Orm().Query().FindOrFail(&admin, id)
		if err != nil && !support.AccountGone(err) {
			_ = views.RenderFailure(ctx, "load impersonator", err).Render()
			return
		}
		if err != nil || !admin.IsPlatformOperator() ||
			admin.SuspendedAt != nil || (services.AdminMFARequired(ctx) && admin.TOTPConfirmedAt == nil) {
			_ = session.Invalidate()
			goravelsession.WriteCookie(ctx, session)
			ctx.Response().Redirect(http.StatusFound, "/admin/login").Render()
			return
		}
	}
	method := ctx.Request().Method()

	if session != nil && session.Get(support.ImpersonatorKey) != nil &&
		method != "GET" && method != "HEAD" && ctx.Request().Path() != "/impersonation/exit" {
		props := map[string]any{"method": method, "path": ctx.Request().Path()}
		if err := services.Log(ctx, "impersonation.write", "", nil, nil, props); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	ctx.Request().Next()
}
