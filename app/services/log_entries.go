package services

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// logEntryHeader matches the first line of a Goravel log entry:
// "[2026-11-20 13:30:14.746] local.error: message".
var logEntryHeader = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2}[ T][\d:.]+)\]\s+([\w-]+)\.(\w+):\s?(.*)$`)

// LogLevelGroups are the buckets the viewer filters and counts by.
var LogLevelGroups = []string{"error", "warning", "info", "debug"}

// LogLevelGroup folds a raw level into one of LogLevelGroups.
func LogLevelGroup(level string) string {
	switch strings.ToLower(level) {
	case "error", "critical", "alert", "emergency", "panic", "fatal":
		return "error"
	case "warning", "warn":
		return "warning"
	case "info", "notice":
		return "info"
	default:
		return "debug"
	}
}

// LogEntry is one parsed entry. Index is its 1-based position in the file.
type LogEntry struct {
	Index   int    `json:"index"`
	Time    string `json:"time"`
	Env     string `json:"env"`
	Level   string `json:"level"`
	Group   string `json:"group"`
	Message string `json:"message"`
	Extra   string `json:"extra"`
}

// LogPage is one page of entries plus the numbers the viewer needs.
type LogPage struct {
	// Truncated: the file is bigger than logScanLimit and only its newest
	// part was read.
	Truncated bool           `json:"truncated"`
	Entries   []LogEntry     `json:"entries"`
	Counts    map[string]int `json:"counts"`
	Total     int            `json:"total"`
	Page      int            `json:"page"`
	PerPage   int            `json:"perPage"`
	LastPage  int            `json:"lastPage"`
}

// LogPageQuery selects a page: newest entries first, optionally narrowed to
// some level groups, to entries containing a literal string and to entries
// logged between From and To (inclusive YYYY-MM-DD days, either may be "").
type LogPageQuery struct {
	Page    int
	PerPage int
	Query   string
	Levels  []string
	Window  LogWindow
}

// LogWindow narrows entries by time: From/To are inclusive YYYY-MM-DD days,
// HourFrom/HourTo inclusive hours of the day ("00"–"23", "" = unset). An
// hour range that wraps midnight ("22" → "02") is allowed. The zero value
// matches every entry.
type LogWindow struct {
	From     string
	To       string
	HourFrom string
	HourTo   string
}

// Contains reports whether an entry stamped "YYYY-MM-DD HH:…" falls in the
// window; with any bound set, entries without a stamp never do.
func (w LogWindow) Contains(stamp string) bool {
	if w == (LogWindow{}) {
		return true
	}
	if len(stamp) < 13 {
		return false
	}
	day, hour := stamp[:10], stamp[11:13]
	if (w.From != "" && day < w.From) || (w.To != "" && day > w.To) {
		return false
	}
	from, to := w.HourFrom, w.HourTo
	switch {
	case from == "" && to == "":
		return true
	case from == "":
		return hour <= to
	case to == "":
		return hour >= from
	case from <= to:
		return hour >= from && hour <= to
	}

	return hour >= from || hour <= to // wraps midnight
}

// logScanLimit is how much of a log file one page view reads (newest part).
const logScanLimit = 64 << 20

// isLogHeader is a cheap pre-check before the header regex: headers start
// with "[YYYY-"; stack traces and continuation lines (most lines) do not.
func isLogHeader(line string) bool {
	return len(line) > 6 && line[0] == '[' && line[1] >= '0' && line[1] <= '9' && line[5] == '-'
}

// logStamp is the "YYYY-MM-DD HH:MM…" stamp of an entry header line.
func logStamp(line string) string {
	if m := logEntryHeader.FindStringSubmatch(line); m != nil {
		return m[1]
	}

	return ""
}

// logDay is the YYYY-MM-DD day of an entry header line, "" otherwise.
func logDay(line string) string {
	if stamp := logStamp(line); stamp != "" {
		return stamp[:10]
	}

	return ""
}

// entryRef locates an entry on disk without keeping its text in memory.
type entryRef struct {
	start, end int64
	group      string
	stamp      string
	hit        bool
}

// Entries pages through the whole file (not just the tail). One streaming
// pass records each entry's byte range, level group and query hit; only the
// requested page is then read back (I11: same whitelist/resolve rules).
func (r *LogFileService) Entries(name string, q LogPageQuery) (LogPage, error) {
	page := LogPage{Entries: []LogEntry{}, Counts: map[string]int{}}
	for _, group := range LogLevelGroups {
		page.Counts[group] = 0
	}

	path, err := r.resolve(name)
	if err != nil {
		return page, err
	}
	file, err := os.Open(path)
	if err != nil {
		return page, fmt.Errorf("open log file: %w", err)
	}
	defer file.Close()

	// A huge file is read from its newest logScanLimit bytes only, starting
	// at the next line, so one page view never scans gigabytes.
	var offset int64
	if info, err := file.Stat(); err == nil && info.Size() > logScanLimit {
		offset = info.Size() - logScanLimit
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return page, fmt.Errorf("seek log file: %w", err)
		}
		page.Truncated = true
	}
	refs := []entryRef{}
	reader := bufio.NewReaderSize(file, 64*1024)
	if page.Truncated {
		partial, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return page, fmt.Errorf("read log file: %w", err)
		}
		offset += int64(len(partial))
	}
	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			trimmed := strings.TrimRight(line, "\r\n")
			var m []string
			if isLogHeader(trimmed) {
				m = logEntryHeader.FindStringSubmatch(trimmed)
			}
			if m != nil || len(refs) == 0 {
				group, stamp := "debug", ""
				if m != nil {
					group, stamp = LogLevelGroup(m[3]), m[1]
				} else if strings.TrimSpace(trimmed) == "" {
					offset += int64(len(line))
					if readErr != nil {
						break
					}
					continue
				}
				refs = append(refs, entryRef{start: offset, group: group, stamp: stamp})
			}
			current := &refs[len(refs)-1]
			current.end = offset + int64(len(line))
			if q.Query != "" && !current.hit && strings.Contains(trimmed, q.Query) {
				current.hit = true
			}
			offset += int64(len(line))
		}
		if readErr != nil {
			if readErr != io.EOF {
				return page, fmt.Errorf("read log file: %w", readErr)
			}
			break
		}
	}

	wanted := map[string]bool{}
	for _, level := range q.Levels {
		wanted[level] = true
	}

	// Newest first: walk the refs backwards, keeping their file positions.
	selected := []int{}
	for i := len(refs) - 1; i >= 0; i-- {
		ref := refs[i]
		if q.Query != "" && !ref.hit {
			continue
		}
		if !q.Window.Contains(ref.stamp) {
			continue
		}
		page.Counts[ref.group]++
		if len(wanted) > 0 && !wanted[ref.group] {
			continue
		}
		selected = append(selected, i)
	}

	perPage := q.PerPage
	if perPage < 1 {
		perPage = 25
	}
	page.PerPage = perPage
	page.Total = len(selected)
	page.LastPage = max(1, (len(selected)+perPage-1)/perPage)
	page.Page = min(max(1, q.Page), page.LastPage)

	from := (page.Page - 1) * perPage
	to := min(from+perPage, len(selected))
	for _, i := range selected[from:to] {
		ref := refs[i]
		buf := make([]byte, ref.end-ref.start)
		if _, err := file.ReadAt(buf, ref.start); err != nil && err != io.EOF {
			return page, fmt.Errorf("read log entry: %w", err)
		}
		page.Entries = append(page.Entries, parseEntry(i+1, string(buf)))
	}

	return page, nil
}

// padStampMillis gives the fraction of a stamp three digits: the logger
// trims trailing zeros ("…:26.03"), which left the time column ragged.
func padStampMillis(stamp string) string {
	dot := strings.LastIndexByte(stamp, '.')
	if dot < 0 {
		return stamp
	}
	if digits := len(stamp) - dot - 1; digits < 3 {
		return stamp + strings.Repeat("0", 3-digits)
	}

	return stamp
}

func parseEntry(index int, raw string) LogEntry {
	raw = strings.TrimRight(raw, "\r\n")
	head, extra, _ := strings.Cut(raw, "\n")
	entry := LogEntry{Index: index, Level: "log", Group: "debug", Message: head, Extra: strings.TrimRight(extra, "\r\n \t")}
	if m := logEntryHeader.FindStringSubmatch(strings.TrimRight(head, "\r")); m != nil {
		entry.Time, entry.Env, entry.Level, entry.Message = padStampMillis(m[1]), m[2], strings.ToLower(m[3]), m[4]
		entry.Group = LogLevelGroup(m[3])
	}

	return entry
}
