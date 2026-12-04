package views

import (
	"crypto/sha256"
	"encoding/base64"
)

// InlineScriptHashes are the CSP sources of the layout's inline scripts
// (the theme boot, which must run before the first paint), so script-src
// allows exactly them and no other inline script.
func InlineScriptHashes() []string {
	sum := sha256.Sum256([]byte(prefsBoot))

	return []string{"'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"}
}
