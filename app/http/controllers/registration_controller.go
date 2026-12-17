package controllers

import (
	"fmt"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// registerOldKey keeps the register form's name and email across a failed
// post, so the visitor does not type them again.
const registerOldKey = "register.old"

// RegistrationController is the member register form: name, email and the
// terms. It mails a link that makes the account, or a login link when the
// address already has one, so the answer never reveals which addresses are
// taken.
type RegistrationController struct {
	auth *services.AuthService
}

func NewRegistrationController() *RegistrationController {
	return &RegistrationController{
		auth: services.NewAuthService(),
	}
}

// Show renders the register form; closed signups send the visitor to the
// login page.
func (r *RegistrationController) Show(ctx http.Context) http.Response {
	if !services.NewSettingsService().Bool(ctx, "auth.signup_enabled") {
		support.FlashError(ctx, services.ErrSignupOff.Error())
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}
	services.StampLoginForm(ctx)

	p := views.NewPage(ctx)
	p.Title = p.T("auth.register.title")
	data := views.RegisterData{
		Sent:             p.FlashSuccess,
		Problem:          p.FlashError,
		Honeypot:         services.LoginHoneypotField,
		TurnstileSiteKey: services.TurnstileSiteKey(ctx),
		Minutes:          services.LinkMinutes(),
	}
	p.FlashSuccess, p.FlashError = "", ""
	if old, ok := ctx.Request().Session().Pull(registerOldKey).(map[string]any); ok {
		data.Name, _ = old["name"].(string)
		data.Email, _ = old["email"].(string)
	}

	return views.Render(ctx, http.StatusOK, views.Register(p, data))
}

// Store answers the register form with "check your email" in every case:
// a new address gets a signup link carrying the name, a taken one its
// login link.
func (r *RegistrationController) Store(ctx http.Context) http.Response {
	if !services.NewSettingsService().Bool(ctx, "auth.signup_enabled") {
		support.FlashError(ctx, services.ErrSignupOff.Error())
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}

	validator, err := ctx.Request().Validate(map[string]any{
		"name":  "required|max:255",
		"email": "required|email",
		"terms": "required",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/register")
	}
	if validator.Fails() {
		ctx.Request().Session().Put(registerOldKey, map[string]any{
			"name": ctx.Request().Input("name"), "email": ctx.Request().Input("email"),
		})
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/register")
	}

	email := services.NormalizeEmail(ctx.Request().Input("email"))
	if answer := screenMailForm(ctx, email, "/register"); answer != nil {
		return answer
	}

	var user models.User
	lookup := facades.Orm().Query().Where("email", email).FirstOrFail(&user)
	if !services.ReserveMail(ctx, services.SignupMail) {
		support.FlashError(ctx, "auth.register.daily_cap")
		return ctx.Response().Redirect(http.StatusFound, "/register")
	}
	if lookup == nil {
		if err := mailLoginLink(&user); err != nil {
			facades.Log().Error(fmt.Sprintf("send magic link mail: %v", err))
		}
	} else {
		raw, err := r.auth.RequestSignupLink(email, ctx.Request().Input("name"))
		if err != nil {
			support.FlashError(ctx, "app.errors.server")
			return ctx.Response().Redirect(http.StatusFound, "/register")
		}
		if err := services.NewMailService().Send("auth.signup", services.VisitorLocale(ctx), email, map[string]string{
			"link":    support.Link("/login/magic/", raw),
			"minutes": strconv.Itoa(services.LinkMinutes()),
		}); err != nil {
			facades.Log().Error(fmt.Sprintf("send signup link mail: %v", err))
		}
	}

	support.FlashSuccess(ctx, "auth.magic_link_sent")
	return ctx.Response().Redirect(http.StatusFound, "/register")
}
