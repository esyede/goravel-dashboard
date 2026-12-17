package services

import (
	"encoding/json"
	"io/fs"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

const SiteFAQVisible = "site.faq_visible"
const SiteContentLimit = 48_000

type SiteQuestion struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

func SiteQuestions(ctx http.Context, locale string) []SiteQuestion {
	raw := NewSettingsService().String(ctx, "site.faq."+locale)
	var rows []SiteQuestion
	if json.Unmarshal([]byte(raw), &rows) == nil && len(rows) > 0 {
		return rows
	}
	keys := []string{"signin", "teams", "link", "role"}
	for _, feature := range []string{FeatureInvitations, FeatureBilling} {
		if FeatureEnabled(ctx, feature) {
			keys = append(keys, feature)
		}
	}
	translator := facades.Lang(ctx)
	rows = make([]SiteQuestion, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, SiteQuestion{
			Question: translator.Get("site.faq."+key+".question", translation.Option{Locale: locale}),
			Answer:   translator.Get("site.faq."+key+".answer", translation.Option{Locale: locale}),
		})
	}
	return rows
}

func NormalizeSiteQuestions(raw string) (string, bool) {
	var rows []SiteQuestion
	if len(raw) > SiteContentLimit || json.Unmarshal([]byte(raw), &rows) != nil || len(rows) < 1 || len(rows) > 20 {
		return "", false
	}
	for i := range rows {
		row := &rows[i]
		row.Question = strings.TrimSpace(row.Question)
		row.Answer = strings.TrimSpace(row.Answer)
		if row.Question == "" || row.Answer == "" || utf8.RuneCountInString(row.Question) > 200 || utf8.RuneCountInString(row.Answer) > 1500 {
			return "", false
		}
	}
	encoded, err := json.Marshal(rows)
	return string(encoded), err == nil && len(encoded) <= SiteContentLimit
}

func SiteTerms(ctx http.Context, locale string) string {
	if stored := NewSettingsService().String(ctx, "site.terms."+locale); stored != "" {
		return SanitizeNewsHTML(stored)
	}
	bundled, err := fs.ReadFile(support.Assets, "resources/views/legal/terms."+locale+".tmpl")
	if err != nil {
		bundled, _ = fs.ReadFile(support.Assets, "resources/views/legal/terms.en.tmpl")
	}
	body := string(bundled)
	if _, contents, found := strings.Cut(body, "</h1>"); found {
		body = contents
	}
	return strings.TrimSpace(body)
}

func NormalizeSiteTerms(raw string) (string, bool) {
	if len(raw) > SiteContentLimit {
		return "", false
	}
	clean := SanitizeNewsHTML(raw)
	return clean, len(clean) <= SiteContentLimit && strings.TrimSpace(NewsPlainText(clean, NewsFormatHTML)) != ""
}
