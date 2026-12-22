package support

import (
	"errors"
	"strconv"

	contractsauth "github.com/goravel/framework/contracts/auth"
	"github.com/goravel/framework/contracts/http"
	goravelerrors "github.com/goravel/framework/errors"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Auth guards (config/auth.go): both are Goravel session guards, so one
// browser may hold a member and an admin login at the same time (D7).
const (
	UserGuard  = "user"
	AdminGuard = "admin"
)

// ImpersonatorKey holds the admin id behind an impersonation (I10).
const ImpersonatorKey = "impersonator_admin_id"

// Guard returns the named session guard, or nil when the request has no
// session (Bearer API, /up, assets): Goravel's session guard needs one.
func Guard(ctx http.Context, name string) contractsauth.GuardDriver {
	if ctx == nil || !ctx.Request().HasSession() {
		return nil
	}

	return facades.Auth(ctx).Guard(name)
}

// GuardID returns the account id the guard holds in the session.
func GuardID(ctx http.Context, name string) (uint, bool) {
	guard := Guard(ctx, name)
	if guard == nil {
		return 0, false
	}

	raw, err := guard.ID()
	if err != nil {
		return 0, false
	}

	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}

	return uint(id), true
}

// LoadGuardAccount loads the account the named guard holds into dest (a
// *models.User or *models.Admin). It replaces guard.User: Goravel's guard
// runs that query with the pooled request context, which database/sql
// keeps reading from a goroutine after the middleware has handed the
// context back to the pool (a data race in goravel/fiber v1.18.1). The
// query here takes no request context.
func LoadGuardAccount(ctx http.Context, name string, dest any) error {
	id, ok := GuardID(ctx, name)
	if !ok {
		return errNoGuardAccount
	}

	return facades.Orm().Query().Where("id", id).FirstOrFail(dest)
}

// AccountGone tells a login whose account no longer exists from a database
// that did not answer: only the first ends the session.
func AccountGone(err error) bool {
	return errors.Is(err, errNoGuardAccount) || errors.Is(err, goravelerrors.OrmRecordNotFound)
}

var errNoGuardAccount = errors.New("auth: no account in session")

// SessionUser loads the session's member on routes without the Authenticate middleware (§4.3).
// The account is memoised on the request for the session's current id, so
// an error page (which asks twice) costs one query; a login or logout in
// between changes the id and reloads.
func SessionUser(ctx http.Context) *models.User {
	id, ok := GuardID(ctx, UserGuard)
	if !ok {
		return nil
	}
	if user := User(ctx); user != nil && user.ID == id {
		return user
	}
	if user, ok := ctx.Value(sessionUserKey).(*models.User); ok && user.ID == id {
		return user
	}

	var user models.User
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&user); err != nil {
		return nil
	}
	ctx.WithValue(sessionUserKey, &user)

	return &user
}

const (
	sessionUserKey  = "support.session_user"
	sessionAdminKey = "support.session_admin"
)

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
	id, ok := GuardID(ctx, AdminGuard)
	if !ok {
		return nil
	}
	if admin := Admin(ctx); admin != nil && admin.ID == id {
		return admin
	}
	if admin, ok := ctx.Value(sessionAdminKey).(*models.Admin); ok && admin.ID == id {
		return admin
	}

	var admin models.Admin
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&admin); err != nil {
		return nil
	}
	ctx.WithValue(sessionAdminKey, &admin)

	return &admin
}

// Team returns the membership-checked team loaded by the TeamAccess middleware (§4.3).
func Team(ctx http.Context) *models.Team {
	if team, ok := ctx.Value("team").(*models.Team); ok {
		return team
	}

	return nil
}

// LoginUser starts the member session and drops any stale impersonation
// state. The guard swaps the session id (session fixation guard, §4.3).
func LoginUser(ctx http.Context, id uint) {
	ctx.Request().Session().Forget(ImpersonatorKey)
	login(ctx, UserGuard, id)
}

// LoginAdmin starts the admin session. Logging in as an admin ends an
// impersonation in progress, so the panel never opens while acting as a
// user (I10).
func LoginAdmin(ctx http.Context, id uint) {
	if ctx.Request().Session().Get(ImpersonatorKey) != nil {
		ctx.Request().Session().Forget(ImpersonatorKey)
		LogoutGuard(ctx, UserGuard)
	}
	login(ctx, AdminGuard, id)
}

// LogoutGuard ends one identity, keeping the other (and flashes) in the session.
func LogoutGuard(ctx http.Context, name string) {
	if guard := Guard(ctx, name); guard != nil {
		if err := guard.Logout(); err != nil {
			facades.Log().Error("logout " + name + ": " + err.Error())
		}
	}
}

func login(ctx http.Context, name string, id uint) {
	guard := Guard(ctx, name)
	if guard == nil {
		return
	}

	if _, err := guard.LoginUsingID(id); err != nil {
		facades.Log().Error("login " + name + ": " + err.Error())
	}
}
