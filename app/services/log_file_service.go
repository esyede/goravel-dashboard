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
	"time"

	"goravel/app/support"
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
	// First and Last are the days (YYYY-MM-DD) of the first and last entry
	// header in the file, "" when none is found near its start or end.
	First string `json:"first"`
	Last  string `json:"last"`
}

// logSpanBytes is how much of each end of a file span() reads.
const logSpanBytes = 64 * 1024

// span finds the first entry day near the start of the file and the last
// near its end, reading at most logSpanBytes from each end.
func logSpan(path string, size int64) (string, string) {
	file, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer file.Close()

	read := func(offset, length int64) []string {
		buf := make([]byte, length)
		n, _ := file.ReadAt(buf, offset)
		return strings.Split(string(buf[:n]), "\n")
	}
	length := min(size, logSpanBytes)

	first, last := "", ""
	for _, line := range read(0, length) {
		if day := logDay(strings.TrimRight(line, "\r")); day != "" {
			first = day
			break
		}
	}
	lines := read(size-length, length)
	for i := len(lines) - 1; i >= 0; i-- {
		if day := logDay(strings.TrimRight(lines[i], "\r")); day != "" {
			last = day
			break
		}
	}

	return first, last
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
		first, last := logSpan(filepath.Join(LogDir, entry.Name()), info.Size())
		files = append(files, LogFile{
			Name:     entry.Name(),
			Size:     info.Size(),
			Modified: info.ModTime().In(support.DisplayZone()).Format(time.DateTime),
			First:    first,
			Last:     last,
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

// LogMatchPage is one page of "search all" matches plus the numbers the
// viewer needs to page through them (mirrors LogPage).
type LogMatchPage struct {
	Matches  []LogMatch `json:"matches"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PerPage  int        `json:"perPage"`
	LastPage int        `json:"lastPage"`
	Capped   bool       `json:"capped"`
}

// SearchAll runs a literal search over the tail of every log file, newest
// first, collecting at most limit matches (I11: same whitelist and tail cap),
// and returns the requested page of them. from/to (YYYY-MM-DD, either may be
// "") keep lines of entries logged on those days; continuation lines belong
// to the entry above them.
func (r *LogFileService) SearchAll(query string, window LogWindow, limit, page, perPage int) (LogMatchPage, error) {
	if perPage < 1 {
		perPage = 25
	}
	if page < 1 {
		page = 1
	}
	result := LogMatchPage{Matches: []LogMatch{}, Page: page, PerPage: perPage, LastPage: 1}
	if strings.TrimSpace(query) == "" {
		return result, nil
	}

	files, err := r.List()
	if err != nil {
		return result, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Modified > files[j].Modified })

	matches := []LogMatch{}
	for _, file := range files {
		content, err := r.Tail(file.Name)
		if err != nil {
			continue
		}
		stamp := ""
		for i, line := range strings.Split(content, "\n") {
			if lineStamp := logStamp(line); lineStamp != "" {
				stamp = lineStamp
			}
			if !strings.Contains(line, query) || !window.Contains(stamp) {
				continue
			}
			matches = append(matches, LogMatch{File: file.Name, Line: i + 1, Text: line})
			if len(matches) >= limit {
				result.Capped = true
				break
			}
		}
		if result.Capped {
			break
		}
	}

	total := len(matches)
	lastPage := (total + perPage - 1) / perPage
	if lastPage < 1 {
		lastPage = 1
	}
	if page > lastPage {
		page = lastPage
	}
	start := (page - 1) * perPage
	end := start + perPage
	if end > total {
		end = total
	}

	result.Matches = matches[start:end]
	result.Total = total
	result.Page = page
	result.LastPage = lastPage

	return result, nil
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
