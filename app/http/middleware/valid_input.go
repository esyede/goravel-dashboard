package middleware

import (
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/http"
)

type validInput struct{}

// ValidInput rejects a request whose route, query or form values (or keys)
// are not valid UTF-8 or carry control characters other than tab and line
// breaks. Such bytes have no use in any form here, and the database would
// refuse them (PostgreSQL: NUL and invalid UTF-8), turning a save into a
// silent failure and a search into a logged SQL error. Uploaded files are
// not affected (only text values are checked). Emoji and every other
// printable Unicode text pass.
func ValidInput() http.Middleware {
	return &validInput{}
}

func (r *validInput) Signature() string {
	return "valid_input"
}

func (r *validInput) Handle(ctx http.Context) {
	for key, value := range ctx.Request().All() {
		if !CleanText(key) || !cleanValue(value) {
			ctx.Request().AbortWithStatus(http.StatusBadRequest)
			return
		}
	}

	ctx.Request().Next()
}

func cleanValue(value any) bool {
	switch v := value.(type) {
	case string:
		return CleanText(v)
	case []string:
		for _, item := range v {
			if !CleanText(item) {
				return false
			}
		}
	case []any:
		for _, item := range v {
			if !cleanValue(item) {
				return false
			}
		}
	case map[string]any:
		for key, item := range v {
			if !CleanText(key) || !cleanValue(item) {
				return false
			}
		}
	}

	return true
}

// CleanText reports whether s is valid UTF-8 without control characters
// (tab, CR and LF are allowed).
func CleanText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}

	return !strings.ContainsFunc(s, func(c rune) bool {
		return (c < 0x20 && c != '\t' && c != '\n' && c != '\r') || c == 0x7f
	})
}
