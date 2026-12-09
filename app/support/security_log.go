package support

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// SecurityWarning writes one structured warning for a refused request (a
// rate-limit hit, a bad magic link). These go to the log, not to
// activity_logs: anyone can cause them, so they must not fill a table. The
// line names the kind and the IP only, never the address or the token.
func SecurityWarning(ctx http.Context, event, kind string) {
	facades.Log().With(map[string]any{"event": event, "kind": kind, "ip": ClientIP(ctx)}).Warning("security: " + event)
}
