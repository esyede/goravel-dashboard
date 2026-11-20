package admin

import (
	"fmt"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type AdminController struct {
	admins *services.AdminService
}

func NewAdminController() *AdminController {
	return &AdminController{
		admins: services.NewAdminService(),
	}
}

// Index lists every panel admin (§6, M9-3).
func (r *AdminController) Index(ctx http.Context) http.Response {
	var admins []models.Admin
	_ = facades.Orm().Query().OrderBy("id").Get(&admins)

	rows := make([]any, 0, len(admins))
	for _, admin := range admins {
		row := map[string]any{
			"id":        admin.ID,
			"name":      admin.Name,
			"email":     admin.Email,
			"suspended": admin.SuspendedAt != nil,
		}
		if admin.LastLoginAt != nil {
			row["lastLoginAt"] = admin.LastLoginAt.ToDateTimeString()
		}
		rows = append(rows, row)
	}

	return app.NewInertiaResponse(ctx, "admin/admins/index", inertia.Props{
		"admins": rows,
		"self":   support.Admin(ctx).ID,
	})
}

// Store creates an admin from the panel (D8, M9-3).
func (r *AdminController) Store(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"name":  "required|string|max:255",
		"email": "required|email|max:255",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}
	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}

	admin, err := r.admins.Create(ctx.Request().Input("name"), ctx.Request().Input("email"))
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}

	if err := services.Log(ctx, "admin.admin_created", "admin", &admin.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.admins.created")
	return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
}

// Update edits the admin's name, email and active state (§6, M9-3).
// The active flag rides on the existing PATCH route so a deactivated admin
// can be brought back without inventing new routes.
func (r *AdminController) Update(ctx http.Context) http.Response {
	admin, ok := r.findAdmin(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	validator, err := ctx.Request().Validate(map[string]any{
		"name":  "required|string|max:255",
		"email": "required|email|max:255",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}
	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}

	before := map[string]any{"name": admin.Name, "email": admin.Email}
	if err := r.admins.Update(admin, ctx.Request().Input("name"), ctx.Request().Input("email")); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}

	props := map[string]any{
		"name_changed":  before["name"] != admin.Name,
		"email_changed": before["email"] != admin.Email,
	}
	if err := services.Log(ctx, "admin.admin_updated", "admin", &admin.ID, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	switch ctx.Request().Input("active") {
	case "false":
		wasActive := admin.SuspendedAt == nil
		if err := r.admins.Deactivate(support.Admin(ctx), admin); err != nil {
			support.FlashServiceError(ctx, err)

			return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
		}
		if wasActive {
			if err := services.Log(ctx, "admin.admin_deactivated", "admin", &admin.ID, nil, nil); err != nil {
				facades.Log().Error(fmt.Sprintf("activity log: %v", err))
			}
		}
		support.FlashSuccess(ctx, "admin.admins.deactivated")
	case "true":
		wasSuspended := admin.SuspendedAt != nil
		r.admins.Reactivate(admin)
		if wasSuspended {
			if err := services.Log(ctx, "admin.admin_reactivated", "admin", &admin.ID, nil, nil); err != nil {
				facades.Log().Error(fmt.Sprintf("activity log: %v", err))
			}
		}
		support.FlashSuccess(ctx, "admin.admins.updated")
	default:
		support.FlashSuccess(ctx, "admin.admins.updated")
	}

	return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
}

// Deactivate suspends the admin with the M9-3 guard rails (I9).
func (r *AdminController) Deactivate(ctx http.Context) http.Response {
	admin, ok := r.findAdmin(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	if err := r.admins.Deactivate(support.Admin(ctx), admin); err != nil {
		support.FlashServiceError(ctx, err)

		return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
	}

	if err := services.Log(ctx, "admin.admin_deactivated", "admin", &admin.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.admins.deactivated")
	return ctx.Response().Redirect(http.StatusFound, "/admin/admins")
}

// findAdmin resolves the {admin} route parameter (M9-3).
func (r *AdminController) findAdmin(ctx http.Context) (*models.Admin, bool) {
	id, _ := strconv.Atoi(ctx.Request().Route("admin"))

	var admin models.Admin
	if id < 1 || facades.Orm().Query().Where("id", id).FirstOrFail(&admin) != nil {
		return nil, false
	}

	return &admin, true
}
