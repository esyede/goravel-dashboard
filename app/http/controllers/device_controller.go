package controllers

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// DeviceController: the member's signed-in devices (feature "devices") and
// the "this wasn't me" link from the new-device email.
type DeviceController struct {
	devices *services.DeviceService
}

func NewDeviceController() *DeviceController {
	return &DeviceController{devices: services.NewDeviceService()}
}

// Index lists the member's devices, this one first.
func (r *DeviceController) Index(ctx http.Context) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("devices.title")
	p.Subtitle = p.T("devices.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.account.label")}, {Label: p.Title}}

	current := services.CurrentDeviceID(ctx)
	devices, err := r.devices.Active(support.User(ctx))
	if err != nil {
		return views.RenderFailure(ctx, "list devices", err)
	}
	rows := views.DeviceRows(devices, current, support.Zone(ctx))
	for i, row := range rows {
		if row.Current && i > 0 {
			rows[0], rows[i] = rows[i], rows[0]
		}
	}

	return views.Render(ctx, http.StatusOK, views.DevicesPage(p, rows))
}

// Destroy signs one other device out (this one signs out via Log out).
func (r *DeviceController) Destroy(ctx http.Context) http.Response {
	id, _ := strconv.ParseUint(ctx.Request().Route("device"), 10, 64)
	if uint(id) == services.CurrentDeviceID(ctx) {
		support.FlashError(ctx, "devices.cannot_revoke_current")
		return ctx.Response().Redirect(http.StatusFound, "/settings/devices")
	}

	user := support.User(ctx)
	row, err := r.devices.Revoke(user, uint(id))
	if errors.Is(err, services.ErrDeviceNotFound) {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/settings/devices")
	}
	r.log(ctx, "device.revoked", user, map[string]any{"device": services.DeviceName(row)})
	support.FlashSuccess(ctx, "devices.revoked")

	return ctx.Response().Redirect(http.StatusFound, "/settings/devices")
}

// DestroyOthers signs out every device except this one.
func (r *DeviceController) DestroyOthers(ctx http.Context) http.Response {
	user := support.User(ctx)
	count, err := r.devices.RevokeOthers(user, services.CurrentDeviceID(ctx))
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/settings/devices")
	}
	r.log(ctx, "device.revoked_others", user, map[string]any{"count": count})
	support.FlashSuccess(ctx, "devices.revoked_others")

	return ctx.Response().Redirect(http.StatusFound, "/settings/devices")
}

// ShowRevoke is the confirmation page behind the email link. GET never
// signs anything out: mail scanners open links.
func (r *DeviceController) ShowRevoke(ctx http.Context) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("devices.email_revoke_title")
	data := views.DeviceRevokeData{Token: ctx.Request().Route("token")}

	row, err := r.devices.FindByToken(data.Token)
	if err != nil {
		data.Missing = true
	} else {
		data.Device, data.IP = services.DeviceName(row), row.IP
		data.SignedIn = support.StampTime(support.Zone(ctx), row.CreatedAt, "Y-m-d H:i")
	}

	return views.Render(ctx, http.StatusOK, views.DeviceRevokePage(p, data))
}

// Revoke signs the device out from the email link (one use; works without
// being signed in, since the owner may be locked out).
func (r *DeviceController) Revoke(ctx http.Context) http.Response {
	row, err := r.devices.RevokeByToken(ctx.Request().Route("token"))
	if errors.Is(err, services.ErrDeviceNotFound) {
		support.FlashError(ctx, "devices.email_revoke_missing")
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}
	if err != nil {
		// The link still works: back to it, to try again.
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/devices/revoke/"+ctx.Request().Route("token"))
	}

	if err := services.Log(ctx, "device.revoked_by_email", "user", &row.UserID, nil, map[string]any{"device": services.DeviceName(row), "ip": row.IP}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "devices.email_revoked")

	return ctx.Response().Redirect(http.StatusFound, "/login")
}

func (r *DeviceController) log(ctx http.Context, action string, user *models.User, props map[string]any) {
	if err := services.Log(ctx, action, "user", &user.ID, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
}
