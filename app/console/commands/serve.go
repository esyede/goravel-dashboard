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

// Serve is the development server without Docker: it points .env at the
// SQLite development database (storage/dev.sqlite), runs the migrations and
// serves. The same command runs on Linux, macOS and Windows (`go run .
// artisan serve`, or `bin/server artisan serve` for a built binary).
type Serve struct {
}

func (r *Serve) Signature() string {
	return "serve"
}

func (r *Serve) Description() string {
	return "Development server without Docker: SQLite (" + DevDatabase + "), migrate and serve"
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
	patched := DevEnvFile(string(content))
	if created || patched != string(content) {
		if err := os.WriteFile(".env", []byte(patched), 0644); err != nil {
			return err
		}
	}
	if created {
		ctx.Info("Created .env from .env.example")
	}

	// The runs below start this binary again: the current process booted on
	// the .env from before the patch, so its database config is stale.
	if !HasAppKey(patched) {
		if err := runSelf("artisan", "key:generate"); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(DevDatabase), 0o755); err != nil {
		return err
	}
	if err := runSelf("artisan", "migrate"); err != nil {
		return err
	}

	ctx.Info("Database: " + DevDatabase + " (SQLite)")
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
	for _, line := range strings.Split(content, "\n") {
		if value, ok := strings.CutPrefix(line, "APP_KEY="); ok {
			return strings.TrimSpace(value) != ""
		}
	}

	return false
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
