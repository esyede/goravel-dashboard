package support

import (
	"strconv"
	"time"

	"github.com/goravel/framework/facades"
)

// BootID differs on every start of the server process.
var BootID = strconv.FormatInt(time.Now().UnixNano(), 36)

// LiveReloadPath is the dev-only event stream /ui/dev-reload.js listens to.
const LiveReloadPath = "/dev/reload"

// LiveReloadStreamFor bounds one event stream: the browser reconnects
// after it (one request line in the log every few minutes per visible tab
// instead of one a second). Tests set it to 0.
var LiveReloadStreamFor = 5 * time.Minute

// LiveReload is on under air (.air.toml sets DEV_LIVE_RELOAD=true) and only
// with APP_ENV=local: pages load /ui/dev-reload.js, which reloads them once
// the server restarts with a new BootID.
func LiveReload() bool {
	return facades.Config().GetString("app.env") == "local" && facades.Config().EnvBool("DEV_LIVE_RELOAD", false)
}
