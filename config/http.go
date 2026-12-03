package config

import (
	"strings"

	fiberfacades "github.com/goravel/fiber/facades"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()

	var trustedProxies []string
	for _, proxy := range strings.Split(config.EnvString("HTTP_TRUSTED_PROXIES", ""), ",") {
		if proxy = strings.TrimSpace(proxy); proxy != "" {
			trustedProxies = append(trustedProxies, proxy)
		}
	}
	config.Add("http", map[string]any{
		"default": "fiber",
		// HTTP Drivers
		"drivers": map[string]any{
			"fiber": map[string]any{
				// immutable mode, see https://docs.gofiber.io/#zero-allocation
				// WARNING: This option is dangerous. Only change it if you fully understand the potential consequences.
				"immutable": true,
				// prefork mode, see https://docs.gofiber.io/api/fiber/#config
				"prefork": false,
				// Optional, default is 4096 KB
				"body_limit":   12288, // KB: room for the two KYC photos (5 MB each)
				"header_limit": 4096,
				// Behind a reverse proxy: read the client IP (rate limits, audit
				// log) from this header, but only for requests coming from
				// HTTP_TRUSTED_PROXIES (comma-separated IPs/CIDRs). Unset = use
				// the socket address; the header is never trusted from others.
				// Without trusted proxies Fiber would take the header from any
				// client (a spoofed IP per request defeats every rate limit),
				// so it is only read when HTTP_TRUSTED_PROXIES is set.
				"proxy_header":               proxyHeader(config.EnvString("HTTP_PROXY_HEADER", ""), trustedProxies),
				"enable_trusted_proxy_check": len(trustedProxies) > 0,
				"trusted_proxies":            trustedProxies,
				"route": func() (route.Route, error) {
					return fiberfacades.Route("fiber"), nil
				},
				// No "template" engine: pages are templ components rendered by
				// app/views (compiled into the binary), not ctx.Response().View().
			},
		},
		// HTTP URL
		"url": config.Env("APP_URL", "http://localhost"),
		// HTTP Host
		"host": config.Env("APP_HOST", "127.0.0.1"),
		// HTTP Port
		"port": config.Env("APP_PORT", "3000"),
		// HTTP Timeout in seconds. Above the payment gateway's own timeout
		// (8s, app/services/tripay.go): a slow gateway answer must not turn
		// into a 408 while the payment is still being created, or the
		// customer retries and ends up with two live payment codes.
		"request_timeout": config.Env("HTTP_REQUEST_TIMEOUT", 10),
		// CSRF protection for session-based (browser) requests. Off by default
		// only under APP_ENV=testing so suites can post without tokens;
		// tests/feature/csrf_test.go switches it on.
		"csrf": config.Env("HTTP_CSRF", config.Env("APP_ENV", "production") != "testing"),
		// HTTPS Configuration
		"tls": map[string]any{
			// HTTPS Host
			"host": config.Env("APP_HOST", "127.0.0.1"),
			// HTTPS Port
			"port": config.Env("APP_PORT", "3000"),
			// SSL Certificate, you can put the certificate in /public folder
			"ssl": map[string]any{
				// ca.pem
				"cert": "",
				// ca.key
				"key": "",
			},
		},
		// HTTP Client Configuration
		"client": map[string]any{
			"base_url":                config.GetString("HTTP_CLIENT_BASE_URL"),
			"timeout":                 config.GetDuration("HTTP_CLIENT_TIMEOUT"),
			"max_idle_conns":          config.GetInt("HTTP_CLIENT_MAX_IDLE_CONNS"),
			"max_idle_conns_per_host": config.GetInt("HTTP_CLIENT_MAX_IDLE_CONNS_PER_HOST"),
			"max_conns_per_host":      config.GetInt("HTTP_CLIENT_MAX_CONN_PER_HOST"),
			"idle_conn_timeout":       config.GetDuration("HTTP_CLIENT_IDLE_CONN_TIMEOUT"),
		},
	})
}

func proxyHeader(header string, trustedProxies []string) string {
	if len(trustedProxies) == 0 {
		return ""
	}

	return header
}
