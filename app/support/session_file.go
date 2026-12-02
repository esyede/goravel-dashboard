package support

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SessionFiles is the file session driver used instead of the framework's.
// The framework's driver serialises every read and write of every session
// behind one process-wide mutex and rewrites the file after each request,
// which caps throughput at one disk write at a time. This one:
//
//   - takes no global lock: writes go to a temp file renamed into place, so
//     readers never see a half-written session;
//   - skips the write when the data did not change (most requests), only
//     refreshing the file's time now and then to keep the session alive;
//   - garbage-collects without blocking requests.
type SessionFiles struct {
	dir      string
	lifetime time.Duration
}

func NewSessionFiles(dir string, lifetimeMinutes int) *SessionFiles {
	if lifetimeMinutes < 1 {
		lifetimeMinutes = 120
	}

	return &SessionFiles{dir: dir, lifetime: time.Duration(lifetimeMinutes) * time.Minute}
}

const sessionTempPrefix = ".tmp-"

func (s *SessionFiles) Open(string, string) error { return nil }

func (s *SessionFiles) Close() error { return nil }

func (s *SessionFiles) path(id string) string {
	return filepath.Join(s.dir, filepath.Base(id))
}

func (s *SessionFiles) Read(id string) (string, error) {
	path := s.path(id)
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	if time.Since(info.ModTime()) > s.lifetime {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}

	return string(data), nil
}

func (s *SessionFiles) Write(id string, data string) error {
	path := s.path(id)
	if info, err := os.Stat(path); err == nil {
		if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, []byte(data)) {
			// Unchanged: keep the idle timer sliding without a rewrite. A
			// touch every lifetime/8 is plenty (15 minutes at 120).
			if time.Since(info.ModTime()) > s.lifetime/8 {
				now := time.Now()
				_ = os.Chtimes(path, now, now)
			}
			return nil
		}
	}

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, sessionTempPrefix+"*")
	if err != nil {
		return err
	}
	if _, err := tmp.WriteString(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}

	return nil
}

func (s *SessionFiles) Destroy(id string) error {
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// Gc removes sessions idle for longer than maxLifetime seconds, and temp
// files left behind by a crash.
func (s *SessionFiles) Gc(maxLifetime int) error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	cutoff := time.Now().Add(-time.Duration(maxLifetime) * time.Second)
	tmpCutoff := time.Now().Add(-time.Minute)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue // removed meanwhile
		}
		limit := cutoff
		if strings.HasPrefix(entry.Name(), sessionTempPrefix) {
			limit = tmpCutoff
		}
		if info.ModTime().Before(limit) {
			_ = os.Remove(filepath.Join(s.dir, entry.Name()))
		}
	}

	return nil
}
