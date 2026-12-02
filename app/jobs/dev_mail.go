package jobs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// devMailDir is where the "dev" mail driver stores captured mails.
const devMailDir = "storage/mail"

// StoreDevMail writes one rendered mail as a standalone HTML file in dir and
// returns its path. The name sorts by time and takes a counter when taken,
// so a second mail never overwrites the first.
func StoreDevMail(dir, to, subject, html string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := time.Now().Format("2006-01-02_15-04-05") + "_" + mailSlug(to) + "_" + mailSlug(subject)
	path := filepath.Join(dir, base+".html")
	for n := 2; fileExists(path); n++ {
		path = filepath.Join(dir, fmt.Sprintf("%s-%d.html", base, n))
	}

	return path, os.WriteFile(path, []byte(html), 0o644)
}

// fileExists reports whether path is an existing file.
func fileExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// mailSlug turns a mail address or subject into a portable filename part
// (lowercase letters and digits, everything else becomes "-").
func mailSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}

	return strings.Trim(b.String(), "-")
}
