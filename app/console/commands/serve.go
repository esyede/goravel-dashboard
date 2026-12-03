package commands

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/facades"
)

// DevDatabase is the SQLite file every serve run points .env at.
const DevDatabase = "storage/dev.sqlite"

// Serve is the development server without Docker: a missing .env is copied
// from .env.example and pointed at the SQLite development database
// (storage/dev.sqlite); an existing .env is used as it is (its database is
// never rewritten). It then runs the migrations and serves. The same command runs on Linux, macOS and Windows (`go run .
// artisan serve`, or `bin/server artisan serve` for a built binary).
type Serve struct {
}

func (r *Serve) Signature() string {
	return "serve"
}

func (r *Serve) Description() string {
	return "Development server without Docker: migrate and serve (a new .env uses SQLite, " + DevDatabase + ")"
}

func (r *Serve) Extend() command.Extend {
	return command.Extend{}
}

func (r *Serve) Handle(ctx console.Context) error {
	content, err := os.ReadFile(".env")
	created := false
	if err != nil {
		content, err = os.ReadFile(".env.example")
		if err != nil {
			return errors.New("no .env and no .env.example to copy: run from the project root")
		}
		created = true
	}
	env := string(content)
	if created {
		env = DevEnvFile(env)
		if err := os.WriteFile(".env", []byte(env), 0644); err != nil {
			return err
		}
		ctx.Info("Created .env from .env.example (SQLite at " + DevDatabase + ")")
	}

	// The runs below start this binary again: the current process booted
	// before .env existed or had its key, so its config may be stale.
	if !HasAppKey(env) {
		if err := runSelf("artisan", "key:generate"); err != nil {
			return err
		}
	}
	if EnvValue(env, "DB_CONNECTION") == "sqlite" {
		if err := os.MkdirAll(filepath.Dir(EnvValue(env, "DB_DATABASE")), 0o755); err != nil {
			return err
		}
	}
	if err := runSelf("artisan", "migrate"); err != nil {
		return err
	}

	ctx.Info("Database: " + EnvValue(env, "DB_CONNECTION") + " " + EnvValue(env, "DB_DATABASE") + " (from .env)")
	ctx.Info("App: http://localhost:" + facades.Config().EnvString("APP_PORT", "3000") + "  (Ctrl+C to stop)")
	if err := runSelf(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		return err
	}

	return nil
}

// DevEnvFile rewrites env file content for the SQLite development database,
// keeping every other line; missing keys are appended.
func DevEnvFile(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	found := map[string]bool{}
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "DB_CONNECTION="):
			lines[i] = "DB_CONNECTION=sqlite"
			found["DB_CONNECTION"] = true
		case strings.HasPrefix(line, "DB_DATABASE="):
			lines[i] = "DB_DATABASE=" + DevDatabase
			found["DB_DATABASE"] = true
		}
	}
	for _, kv := range [][2]string{{"DB_CONNECTION", "sqlite"}, {"DB_DATABASE", DevDatabase}} {
		if !found[kv[0]] {
			lines = append(lines, kv[0]+"="+kv[1])
		}
	}

	return strings.Join(lines, "\n")
}

// HasAppKey reports whether env content holds a non-empty APP_KEY.
func HasAppKey(content string) bool {
	return EnvValue(content, "APP_KEY") != ""
}

// EnvValue is key's value in env content, unquoted; "" when absent.
func EnvValue(content, key string) string {
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}

	return ""
}

// runSelf runs this binary again with args and waits: "artisan …" for a
// command, no args for the server itself (main).
func runSelf(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	return cmd.Run()
}
