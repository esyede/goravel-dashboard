package support

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/goravel/framework/facades"
)

// CheckAppKey is run by main before the framework boots the server. The
// framework stops on a missing or malformed APP_KEY with exit code 0, which
// a supervisor restarting only on failure reads as a clean stop: the app
// would stay down silently. Commands (artisan …, key:generate among them)
// are left to the framework.
func CheckAppKey(args []string) error {
	envFile := ".env"
	for i, arg := range args {
		if arg == "artisan" {
			return nil
		}
		if value, ok := strings.CutPrefix(arg, "--env="); ok {
			envFile = value
		} else if (arg == "--env" || arg == "-e") && i+1 < len(args) {
			envFile = args[i+1]
		}
	}

	key, set := os.LookupEnv("APP_KEY")
	if !set {
		if content, err := os.ReadFile(envFile); err == nil {
			key = envValue(string(content), "APP_KEY")
		}
	}
	switch {
	case key == "":
		return fmt.Errorf("APP_KEY is not set: run `artisan key:generate` or set the APP_KEY variable")
	case len(key) != 32:
		return fmt.Errorf("APP_KEY must be 32 characters long (it is %d)", len(key))
	}

	return nil
}

func envValue(content, key string) string {
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}

	return ""
}

// Preflight lists the configuration the server should not start with.
// Problems stop a production server (APP_ENV=production): debug pages that
// leak SQL and stack traces, links pointing at localhost, mail stored on
// disk instead of sent. Warnings are logged and the server starts.
func Preflight() (problems, warnings []string) {
	config := facades.Config()
	env := config.GetString("app.env")
	if env == "testing" {
		return nil, nil
	}

	appURL := AppURL()
	parsed, err := url.Parse(appURL)
	host := ""
	if err == nil {
		host = parsed.Hostname()
	}
	local := host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || isLoopback(host)
	mailDev := config.GetString("mail.driver") == "dev"

	if env == "local" {
		if !local {
			warnings = append(warnings, fmt.Sprintf("APP_ENV is local but APP_URL is %s: set APP_ENV=production on a public server (debug pages, mail stored in storage/mail)", appURL))
		}

		return problems, warnings
	}

	report := &warnings
	if env == "production" {
		report = &problems
	}
	if config.GetBool("app.debug") {
		*report = append(*report, "APP_DEBUG is true: error pages show stack traces and SQL; set APP_DEBUG=false")
	}
	if err != nil || parsed.Scheme == "" || local {
		*report = append(*report, fmt.Sprintf("APP_URL is %q: links in mails would point there; set it to the public address", appURL))
	}
	if mailDev {
		*report = append(*report, "MAIL_DRIVER is \"dev\": mails are stored in storage/mail, not sent; set MAIL_DRIVER=smtp")
	}

	if env == "production" && !config.GetBool("app.admin_require_mfa") {
		warnings = append(warnings, "ADMIN_REQUIRE_MFA is false: a mailbox alone opens the admin panel; remove it to require operator TOTP")
	}
	if parsed != nil && parsed.Scheme == "http" && !local {
		warnings = append(warnings, "APP_URL is http://: HSTS and Secure session cookies stay off; publish the app over HTTPS")
	}
	if config.GetString("cache.default") == "memory" || config.GetString("session.default") == "file" {
		warnings = append(warnings, "CACHE_STORE=memory / SESSION_DRIVER=file hold rate limits, cached settings and sessions per instance: "+
			"run a single instance, or set CACHE_STORE=redis and SESSION_DRIVER=redis before adding more")
	}
	if config.GetString("database.default") == "sqlite" {
		warnings = append(warnings, "DB_CONNECTION is sqlite: fine for one small instance; use postgres or mysql to run more than one")
	}

	return problems, warnings
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)

	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}
