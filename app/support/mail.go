package support

import (
	"strings"

	"github.com/goravel/framework/facades"
)

// AppURL is the public base URL (http.url, set from APP_URL) without a
// trailing slash.
func AppURL() string {
	return strings.TrimSuffix(facades.Config().GetString("http.url", "http://localhost"), "/")
}

// ServesHTTPS reports whether the app is published over HTTPS (APP_URL
// starts with https://): it switches on HSTS and Secure session cookies.
func ServesHTTPS() bool {
	return strings.HasPrefix(strings.ToLower(AppURL()), "https://")
}

// Link builds an absolute one-time link from http.url (APP_URL) (M1-5, M3-2, M5-1, M6-2).
func Link(path, raw string) string {
	return AppURL() + path + raw
}
