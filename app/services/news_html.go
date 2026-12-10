package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/goravel/framework/facades"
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

	// NewsImagePath is where uploaded images are served.
	NewsImagePath = "/media/news/"
)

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

// NewsImageMaxMB is the largest editor image (news.image_max_mb); the
// too-large message fills it into :mb.
func NewsImageMaxMB() int {
	return max(NewSettingsService().Int(nil, "news.image_max_mb"), 1)
}

// StoreNewsImage saves an editor upload (JPG/PNG/WebP up to
// news.image_max_mb, checked from the bytes) and returns its URL.
func StoreNewsImage(data []byte) (string, error) {
	mime, problem := support.SniffImage(data, NewsImageMaxMB()<<20)
	if problem != "" {
		return "", errors.New("news.errors.image_" + problem)
	}
	ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[mime]
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	name := hex.EncodeToString(random) + "." + ext
	if err := putUpload(NewsImageFolder, name, data); err != nil {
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
	data, err := getUpload(NewsImageFolder, name)
	if err != nil {
		return nil, "", ErrNewsNotFound
	}
	mime := map[string]string{"png": "image/png", "jpg": "image/jpeg", "webp": "image/webp"}[filepath.Ext(name)[1:]]

	return data, mime, nil
}

// PruneNewsImages deletes editor images no article shows and untouched for
// minAge: an image uploaded into a form not saved yet, or taken out of (or
// gone with) an article. Files are listed before the articles are read, so
// an image saved into an article meanwhile is seen as shown.
func PruneNewsImages(minAge time.Duration) (int64, error) {
	disk, err := Disk(UploadDiskName())
	if err != nil {
		return 0, err
	}
	names, err := disk.Files(NewsImageFolder)
	if err != nil {
		return 0, nil // no image uploaded yet
	}
	cutoff := time.Now().Add(-minAge)
	stale := []string{}
	for _, name := range names {
		name = filepath.Base(name)
		if !newsImageName.MatchString(name) {
			continue
		}
		if at, err := disk.LastModified(UploadKey(NewsImageFolder, name)); err == nil && !at.After(cutoff) {
			stale = append(stale, name)
		}
	}
	if len(stale) == 0 {
		return 0, nil
	}
	var bodies []string
	if err := facades.Orm().Query().Model(&models.News{}).Where("format", NewsFormatHTML).Pluck("body", &bodies); err != nil {
		return 0, fmt.Errorf("news bodies: %w", err)
	}
	shown := map[string]bool{}
	for _, body := range bodies {
		for _, match := range newsImageRef.FindAllStringSubmatch(body, -1) {
			shown[match[1]] = true
		}
	}
	deleted := int64(0)
	for _, name := range stale {
		if shown[name] {
			continue
		}
		if err := disk.Delete(UploadKey(NewsImageFolder, name)); err != nil {
			return deleted, fmt.Errorf("delete news image %s: %w", name, err)
		}
		deleted++
	}

	return deleted, nil
}
