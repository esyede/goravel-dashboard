package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/goravel/framework/support/path"
	"github.com/microcosm-cc/bluemonday"

	"goravel/app/models"
	"goravel/app/support"
)

// Rich-text news (D23). The editor posts HTML; it is sanitized against an
// allowlist when saved and again when shown, so an article can carry
// headings, emphasis, lists, alignment, links and uploaded images — and
// never a script, an event handler, a style beyond text-align or an image
// from elsewhere.

const (
	NewsFormatText = "text"
	NewsFormatHTML = "html"

	// NewsImageMaxBytes bounds an image uploaded from the editor.
	NewsImageMaxBytes = 2 << 20
	// NewsImagePath is where uploaded images are served.
	NewsImagePath = "/media/news/"
)

// NewsImageDir holds the editor's uploaded images.
var NewsImageDir = path.Storage("app/news-images")

var newsPolicy = func() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements("p", "br", "h2", "h3", "h4", "strong", "b", "em", "i", "u", "s", "strike", "del",
		"ul", "ol", "li", "blockquote", "hr", "div", "span")
	policy.AllowStyles("text-align").MatchingEnum("left", "center", "right", "justify").OnElements("p", "h2", "h3", "h4", "li", "div", "blockquote")
	policy.AllowAttrs("style").OnElements("p", "h2", "h3", "h4", "li", "div", "blockquote")
	policy.AllowStandardURLs()
	policy.AllowURLSchemes("http", "https", "mailto")
	policy.AllowAttrs("href").OnElements("a")
	policy.RequireNoFollowOnLinks(true)
	policy.AddTargetBlankToFullyQualifiedLinks(true)
	// Images only from our own upload folder.
	policy.AllowAttrs("src").Matching(regexp.MustCompile(`^/media/news/[a-f0-9]{32}\.(png|jpg|webp)$`)).OnElements("img")
	policy.AllowAttrs("alt").OnElements("img")

	return policy
}()

// SanitizeNewsHTML keeps only the allowed markup.
func SanitizeNewsHTML(raw string) string {
	return strings.TrimSpace(newsPolicy.Sanitize(raw))
}

var (
	blockEnd = regexp.MustCompile(`(?i)</(p|h[1-6]|li|div|blockquote)>|<br\s*/?>|<hr\s*/?>`)
	anyTag   = regexp.MustCompile(`<[^>]*>`)
	hasImage = regexp.MustCompile(`(?i)<img\s`)
)

// NewsPlainText is an article's text without markup (excerpts, reading
// time, notifications).
func NewsPlainText(body, format string) string {
	if format != NewsFormatHTML {
		return body
	}
	text := anyTag.ReplaceAllString(blockEnd.ReplaceAllString(body, "\n"), "")

	return strings.TrimSpace(html.UnescapeString(text))
}

// NewsBodyHTML is an article as safe HTML: html bodies re-sanitized, plain
// bodies escaped with a paragraph per blank line.
func NewsBodyHTML(body, format string) string {
	if format == NewsFormatHTML {
		return SanitizeNewsHTML(body)
	}
	var out strings.Builder
	for _, part := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n") {
		if part = strings.TrimSpace(part); part != "" {
			out.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(part), "\n", "<br>") + "</p>")
		}
	}

	return out.String()
}

// NewsRowPlain / NewsRowHTML read a row.
func NewsRowPlain(row *models.News) string { return NewsPlainText(row.Body, row.Format) }
func NewsRowHTML(row *models.News) string  { return NewsBodyHTML(row.Body, row.Format) }

// StoreNewsImage saves an editor upload (JPG/PNG/WebP up to 2 MB, checked
// from the bytes) and returns its URL.
func StoreNewsImage(data []byte) (string, error) {
	mime, problem := support.SniffImage(data, NewsImageMaxBytes)
	if problem != "" {
		return "", errors.New("news.errors.image_" + problem)
	}
	ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[mime]
	if err := os.MkdirAll(NewsImageDir, 0o755); err != nil {
		return "", fmt.Errorf("news image dir: %w", err)
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	name := hex.EncodeToString(random) + "." + ext
	if err := os.WriteFile(filepath.Join(NewsImageDir, name), data, 0o644); err != nil {
		return "", fmt.Errorf("write news image: %w", err)
	}

	return NewsImagePath + name, nil
}

var newsImageName = regexp.MustCompile(`^[a-f0-9]{32}\.(png|jpg|webp)$`)

// NewsImage reads an uploaded image by file name.
func NewsImage(name string) ([]byte, string, error) {
	if !newsImageName.MatchString(name) {
		return nil, "", ErrNewsNotFound
	}
	data, err := os.ReadFile(filepath.Join(NewsImageDir, name))
	if err != nil {
		return nil, "", ErrNewsNotFound
	}
	mime := map[string]string{"png": "image/png", "jpg": "image/jpeg", "webp": "image/webp"}[filepath.Ext(name)[1:]]

	return data, mime, nil
}
