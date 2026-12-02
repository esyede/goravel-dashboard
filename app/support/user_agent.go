package support

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// ParseUserAgent names the browser and operating system of a User-Agent
// header ("Chrome", "macOS") for the device list — no external service, no
// version numbers (they change every few weeks and would make every update
// look like a new device). Unknown agents read as "Unknown".
func ParseUserAgent(ua string) (browser, os string) {
	return uaBrowser(ua), uaOS(ua)
}

// Order matters: Edge and Opera also claim Chrome, Chrome claims Safari.
var uaBrowsers = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"Edge", regexp.MustCompile(`Edg(e|A|iOS)?/`)},
	{"Opera", regexp.MustCompile(`OPR/|Opera`)},
	{"Samsung Internet", regexp.MustCompile(`SamsungBrowser/`)},
	{"Firefox", regexp.MustCompile(`Firefox/|FxiOS/`)},
	{"Chrome", regexp.MustCompile(`Chrome/|CriOS/`)},
	{"Safari", regexp.MustCompile(`Safari/`)},
}

func uaBrowser(ua string) string {
	for _, browser := range uaBrowsers {
		if browser.pattern.MatchString(ua) {
			return browser.name
		}
	}
	if strings.TrimSpace(ua) != "" && !strings.Contains(ua, "Mozilla") {
		// Scripts and HTTP clients: show their product token ("curl").
		name, _, _ := strings.Cut(ua, "/")
		return truncate(name, 40)
	}

	return "Unknown"
}

func uaOS(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "CrOS"):
		return "ChromeOS"
	case strings.Contains(ua, "Mac OS X"), strings.Contains(ua, "Macintosh"):
		return "macOS"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	}

	return "Unknown"
}

// truncate cuts s to at most n bytes without splitting a UTF-8 character
// (Postgres rejects invalid UTF-8) and drops invalid bytes.
func truncate(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}

	return s[:n]
}

// Truncate is truncate for other packages (varchar(255) columns).
func Truncate(s string, n int) string {
	return truncate(s, n)
}
