package config

import (
	"strings"

	"github.com/goravel/fiber"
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
				// The client IP behind a reverse proxy is read by
				// support.ClientIP (see http.client_ip): Fiber reports the
				// socket address only, since it would return a proxy header's
				// raw value (X-Forwarded-For included) as the IP.
				"route": func() (route.Route, error) {
					return fiberfacades.Route("fiber"), nil
				},
				// An empty engine: pages are templ components rendered by
				// app/views (compiled into the binary), not ctx.Response().View().
				// Without it the driver parses every .tmpl in resources/views as
				// a Go template; the mail and legal texts there are not, and the
				// server would not start.
				"template": &fiber.Template{},
			},
		},
		// Client IP behind a reverse proxy (support.ClientIP): the header the
		// proxy sets (X-Real-IP, X-Forwarded-For, CF-Connecting-IP) is read
		// only for requests from HTTP_TRUSTED_PROXIES (IPs/CIDRs).
		"client_ip": map[string]any{
			"header":          proxyHeader(config.EnvString("HTTP_PROXY_HEADER", ""), trustedProxies),
			"trusted_proxies": trustedProxies,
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
		// Seconds to keep serving after SIGTERM while /ready answers 503, so
		// the load balancer takes the instance out first (0 = stop at once).
		"shutdown_drain": config.Env("SHUTDOWN_DRAIN_SECONDS", 0),
		// Brotli/gzip responses (middleware.Compress); false when a proxy in
		// front already compresses.
		"compress": config.Env("HTTP_COMPRESS", true),
		// Connection deadlines in seconds (support.ApplyServerTimeouts):
		// read = request line, headers and body (slow clients, slowloris);
		// idle = keep-alive wait between requests; write = one response,
		// 0 = none so large downloads on slow links finish.
		"timeouts": map[string]any{
			"read":  config.Env("HTTP_READ_TIMEOUT", 60),
			"idle":  config.Env("HTTP_IDLE_TIMEOUT", 120),
			"write": config.Env("HTTP_WRITE_TIMEOUT", 0),
		},
		// CSRF protection for session-based (browser) requests. Off by default
		// only under APP_ENV=testing so suites can post without tokens;
		// tests/feature/csrf_test.go switches it on.
		"csrf": config.Env("HTTP_CSRF", config.Env("APP_ENV", "production") != "testing"),
		// The member login's timing and MX checks (services.LoginBotChecks):
		// off under APP_ENV=testing, where suites post the form without
		// loading it and must not query DNS; their own tests switch them on.
		"bot_checks": config.Env("HTTP_BOT_CHECKS", config.Env("APP_ENV", "production") != "testing"),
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
