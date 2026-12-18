package unit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/assert"

	"goravel/app/support"
	_ "goravel/tests"
)

// The server refuses a missing or malformed APP_KEY with exit 1 (the
// framework exits 0); commands are left to the framework.
func TestCheckAppKey(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, "prod.env")
	t.Setenv("APP_KEY", "")
	os.Unsetenv("APP_KEY")

	assert.Nil(t, support.CheckAppKey([]string{"artisan", "key:generate"}))

	assert.Nil(t, os.WriteFile(envFile, []byte("APP_KEY=\n"), 0o600))
	assert.ErrorContains(t, support.CheckAppKey([]string{"--env=" + envFile}), "not set")

	assert.Nil(t, os.WriteFile(envFile, []byte("APP_KEY=short\n"), 0o600))
	assert.ErrorContains(t, support.CheckAppKey([]string{"--env", envFile}), "32 characters")

	assert.Nil(t, os.WriteFile(envFile, []byte("APP_KEY=\""+strings.Repeat("k", 32)+"\"\n"), 0o600))
	assert.Nil(t, support.CheckAppKey([]string{"--env=" + envFile}))

	t.Setenv("APP_KEY", strings.Repeat("e", 32))
	assert.Nil(t, support.CheckAppKey([]string{"--env=" + filepath.Join(dir, "missing.env")}))
}

// Production refuses debug pages, a localhost APP_URL and the dev mail
// driver; other environments only warn.
func TestPreflight(t *testing.T) {
	config := facades.Config()
	saved := map[string]any{}
	for _, key := range []string{"app.env", "app.debug", "app.admin_require_mfa", "http.url", "mail.driver", "database.default", "cache.default", "session.default"} {
		saved[key] = config.Get(key)
	}
	defer func() {
		for key, value := range saved {
			config.Add(key, value)
		}
	}()

	set := func(env string, debug bool, url, mail, db string) {
		config.Add("app.env", env)
		config.Add("app.debug", debug)
		config.Add("http.url", url)
		config.Add("mail.driver", mail)
		config.Add("database.default", db)
		config.Add("cache.default", "redis")
		config.Add("session.default", "redis")
		config.Add("app.admin_require_mfa", true)
	}

	set("production", false, "https://app.example.com", "smtp", "postgres")
	problems, warnings := support.Preflight()
	assert.Empty(t, problems)
	assert.Empty(t, warnings)

	set("production", true, "http://localhost:3000", "dev", "sqlite")
	problems, warnings = support.Preflight()
	assert.Len(t, problems, 3)
	assert.Contains(t, strings.Join(problems, "\n"), "APP_DEBUG")
	assert.Contains(t, strings.Join(problems, "\n"), "APP_URL")
	assert.Contains(t, strings.Join(problems, "\n"), "MAIL_DRIVER")
	assert.Contains(t, strings.Join(warnings, "\n"), "sqlite")

	set("production", false, "http://app.example.com", "smtp", "postgres")
	problems, warnings = support.Preflight()
	assert.Empty(t, problems)
	assert.Contains(t, strings.Join(warnings, "\n"), "HTTPS")

	set("staging", true, "https://staging.example.com", "dev", "postgres")
	problems, warnings = support.Preflight()
	assert.Empty(t, problems)
	assert.Len(t, warnings, 2)

	set("local", true, "http://localhost:3000", "dev", "sqlite")
	problems, warnings = support.Preflight()
	assert.Empty(t, problems)
	assert.Empty(t, warnings)

	set("local", true, "https://app.example.com", "dev", "postgres")
	_, warnings = support.Preflight()
	assert.Contains(t, strings.Join(warnings, "\n"), "APP_ENV is local")

	// Per-process cache and sessions: fine for one instance, said so once.
	set("production", false, "https://app.example.com", "smtp", "postgres")
	config.Add("session.default", "file")
	problems, warnings = support.Preflight()
	assert.Empty(t, problems)
	assert.Contains(t, strings.Join(warnings, "\n"), "CACHE_STORE=redis")

	// Operator MFA turned off in production is allowed, and said so.
	set("production", false, "https://app.example.com", "smtp", "postgres")
	config.Add("app.admin_require_mfa", false)
	problems, warnings = support.Preflight()
	assert.Empty(t, problems)
	assert.Contains(t, strings.Join(warnings, "\n"), "ADMIN_REQUIRE_MFA")
}
