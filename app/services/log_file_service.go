package services

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/goravel/framework/support/carbon"
)

// ErrLogFileNotFound rejects names outside the I11 whitelist or missing files.
var ErrLogFileNotFound = errors.New("admin.logs.not_found")

// logFilePattern is the I11 whitelist: plain filenames ending in .log only.
var logFilePattern = regexp.MustCompile(`^[a-zA-Z0-9_\-\.]+\.log$`)

// logTailBytes caps how much of a file the viewer reads (I11).
const logTailBytes = 512 * 1024

// LogDir is the single directory the viewer may read (I11).
const LogDir = "storage/logs"

type LogFile struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

type LogFileService struct {
}

func NewLogFileService() *LogFileService {
	return &LogFileService{}
}

// ValidName reports whether a name passes the I11 whitelist.
func ValidLogName(name string) bool {
	return logFilePattern.MatchString(name)
}

// List returns every whitelisted log file in storage/logs (I11).
func (r *LogFileService) List() ([]LogFile, error) {
	entries, err := os.ReadDir(LogDir)
	if err != nil {
		return nil, fmt.Errorf("read log dir: %w", err)
	}

	files := make([]LogFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !ValidLogName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, LogFile{
			Name:     entry.Name(),
			Size:     info.Size(),
			Modified: carbon.New(info.ModTime()).ToDateTimeString(),
		})
	}

	sort.Slice(files, func(i, j int) bool { return files[i].Name > files[j].Name })

	return files, nil
}

// resolve validates the name (I11) and returns the joined path.
func (r *LogFileService) resolve(name string) (string, error) {
	if !ValidLogName(name) {
		return "", ErrLogFileNotFound
	}

	path := filepath.Join(LogDir, filepath.Base(name))
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", ErrLogFileNotFound
	}

	// I11: never follow a symlink out of storage/logs.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || mustAbs(filepath.Dir(resolved)) != mustAbs(LogDir) {
		return "", ErrLogFileNotFound
	}

	return path, nil
}

// Tail returns the last 512 KB of a log file (I11).
func (r *LogFileService) Tail(name string) (string, error) {
	path, err := r.resolve(name)
	if err != nil {
		return "", err
	}

	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open log file: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("stat log file: %w", err)
	}

	start := info.Size() - logTailBytes
	if start < 0 {
		start = 0
	}
	if _, err := file.Seek(start, 0); err != nil {
		return "", fmt.Errorf("seek log file: %w", err)
	}

	buf := make([]byte, info.Size()-start)
	if _, err := io.ReadFull(file, buf); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", fmt.Errorf("read log file: %w", err)
	}

	return string(buf), nil
}

// Search returns line-numbered matches for a literal string within the tail (I11).
func (r *LogFileService) Search(name, query string) ([]string, error) {
	content, err := r.Tail(name)
	if err != nil {
		return nil, err
	}
	if query == "" {
		return nil, nil
	}

	matches := []string{}
	for i, line := range strings.Split(content, "\n") {
		if strings.Contains(line, query) {
			matches = append(matches, fmt.Sprintf("%d: %s", i+1, line))
		}
	}

	return matches, nil
}

// LogMatch is one line that matched a search across every log file.
type LogMatch struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// SearchAll runs a literal search over the tail of every log file, newest
// first, stopping after limit matches (I11: same whitelist and tail cap).
func (r *LogFileService) SearchAll(query string, limit int) ([]LogMatch, error) {
	matches := []LogMatch{}
	if strings.TrimSpace(query) == "" {
		return matches, nil
	}

	files, err := r.List()
	if err != nil {
		return matches, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Modified > files[j].Modified })

	for _, file := range files {
		content, err := r.Tail(file.Name)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(content, "\n") {
			if !strings.Contains(line, query) {
				continue
			}
			matches = append(matches, LogMatch{File: file.Name, Line: i + 1, Text: line})
			if len(matches) >= limit {
				return matches, nil
			}
		}
	}

	return matches, nil
}

// Delete removes a whitelisted log file (I11).
func (r *LogFileService) Delete(name string) error {
	path, err := r.resolve(name)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil {
		return fmt.Errorf("delete log file: %w", err)
	}

	return nil
}

// Path returns the download path for a whitelisted log file (I11).
func (r *LogFileService) Path(name string) (string, error) {
	return r.resolve(name)
}

// TotalSize sums storage/logs usage for the admin status strip (M9-2).
func (r *LogFileService) TotalSize() int64 {
	files, err := r.List()
	if err != nil {
		return 0
	}

	var total int64
	for _, file := range files {
		total += file.Size
	}

	return total
}

func mustAbs(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}

	return abs
}
