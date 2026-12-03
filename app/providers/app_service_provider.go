package providers

import (
	"context"
	"io/fs"
	"path"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

type AppServiceProvider struct {
}

func (receiver *AppServiceProvider) Register(app foundation.Application) {

}

func (receiver *AppServiceProvider) Boot(app foundation.Application) {
	preloadTranslations()
	warnDevMail()
}

// warnDevMail flags the "dev" mail driver outside local development: it is
// the default whenever APP_ENV is not production, so a staging server
// would store every mail in storage/mail instead of sending it.
func warnDevMail() {
	env := facades.Config().GetString("app.env")
	if facades.Config().GetString("mail.driver") != "dev" || env == "local" || env == "testing" {
		return
	}
	facades.Log().Warning("mail: MAIL_DRIVER is \"dev\" on APP_ENV=" + env +
		": mails are stored in storage/mail, not sent. Set MAIL_DRIVER=smtp to deliver them.")
}

// preloadTranslations loads every lang/{locale}/{group}.json once at boot.
// The framework keeps loaded groups in one package-level map guarded only
// by a per-translator mutex, and facades.Lang builds a new translator per
// call: two requests loading a group at the same time could write that map
// concurrently (fatal "concurrent map writes"). With every group loaded
// before serving, requests only ever read it.
func preloadTranslations() {
	locales, err := fs.ReadDir(support.Assets, "lang")
	if err != nil {
		return
	}
	for _, locale := range locales {
		if !locale.IsDir() {
			continue
		}
		groups, err := fs.ReadDir(support.Assets, path.Join("lang", locale.Name()))
		if err != nil {
			continue
		}
		lang := facades.Lang(context.Background())
		lang.SetLocale(locale.Name())
		for _, group := range groups {
			if name, ok := strings.CutSuffix(group.Name(), ".json"); ok && !group.IsDir() {
				_ = lang.Get(name + ".__preload")
			}
		}
	}
}
