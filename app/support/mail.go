package support

import (
	"strings"

	"github.com/goravel/framework/facades"
)

// Link builds an absolute one-time link from APP_URL (M1-5, M3-2, M5-1, M6-2).
func Link(path, raw string) string {
	return strings.TrimSuffix(facades.Config().EnvString("APP_URL", "http://localhost"), "/") + path + raw
}
