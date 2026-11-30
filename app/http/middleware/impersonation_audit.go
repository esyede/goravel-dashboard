package middleware

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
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
