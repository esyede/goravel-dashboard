package unit

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/goravel/framework/support"
	"github.com/stretchr/testify/assert"
)

// htmx attributes are inherited: a boosted link or form inside an element
// with hx-target/hx-swap/hx-select/hx-confirm/… picks them up (a Cancel link
// would swap the next page into the form, a file link would ask to delete).
// Every container that sets one must stop that with hx-disinherit.
func TestHtmxContainersDisinherit(t *testing.T) {
	root := support.RelativePath
	files, err := filepath.Glob(filepath.Join(root, "app/views/*.templ"))
	assert.Nil(t, err)

	tag := regexp.MustCompile(`<([a-z]+)\b((?:[^>"]|"[^"]*")*)>`)
	inheritable := regexp.MustCompile(`hx-(target|swap|select|confirm|include|vals)\b`)
	// Elements that cannot hold a link or a nested form.
	leaf := map[string]bool{"input": true, "button": true, "a": true, "select": true, "textarea": true}

	for _, file := range files {
		raw, err := os.ReadFile(file)
		assert.Nil(t, err)
		for _, match := range tag.FindAllStringSubmatch(string(raw), -1) {
			name, attrs := match[1], match[2]
			if leaf[name] || !inheritable.MatchString(attrs) {
				continue
			}
			assert.Contains(t, attrs, "hx-disinherit", "%s: <%s> sets %s but its children would inherit it", filepath.Base(file), name, inheritable.FindString(attrs))
		}
	}
}

// Confirmations open the page's dialog (views.AskModal via app.js), never
// the browser's confirm() box, and every one names its action: a title and
// a confirm button label, not just the question.
func TestConfirmationsUseTheDialog(t *testing.T) {
	root := support.RelativePath
	files, err := filepath.Glob(filepath.Join(root, "app/views/*.templ"))
	assert.Nil(t, err)

	tag := regexp.MustCompile(`<([a-z]+)\b((?:[^>"]|"[^"]*"|\{[^}]*\})*)>`)
	asks := regexp.MustCompile(`hx-confirm=`)
	found := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		assert.Nil(t, err)
		for _, match := range tag.FindAllStringSubmatch(string(raw), -1) {
			if !asks.MatchString(match[2]) {
				continue
			}
			found++
			assert.Contains(t, match[2], "data-confirm-title=", "%s: <%s hx-confirm> has no title", filepath.Base(file), match[1])
			assert.Contains(t, match[2], "data-confirm-label=", "%s: <%s hx-confirm> has no button label", filepath.Base(file), match[1])
		}
	}
	assert.Greater(t, found, 0)

	script, err := os.ReadFile(filepath.Join(root, "public/ui/app.js"))
	assert.Nil(t, err)
	// The one browser confirm() left is the fallback for a page without the dialog.
	assert.Len(t, regexp.MustCompile(`(?m)^[^/\n]*\bconfirm\(`).FindAll(script, -1), 1, "app.js calls confirm() outside the fallback")
}

// Titles get AdminLTE's tooltip, not the browser's: the bundled AdminLTE
// shows it for any titled element (but form controls) on hover and on
// keyboard focus.
func TestTitledElementsUseTheAppTooltip(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(support.RelativePath, "public/ui/vendor/adminlte-2.0.0/adminlte.min.js"))
	assert.Nil(t, err)
	assert.Contains(t, string(script), `var TIP = '[data-full], [data-toggle="tooltip"], :is([title], [data-original-title]):not(input, select, textarea, option, iframe)';`)
	assert.Contains(t, string(script), `d.addEventListener('mouseover', function (e) {`)
	assert.Contains(t, string(script), `d.addEventListener('focusin', function (e) { var el = closest(e.target, TIP);`)
	// Cut-short text: the tooltip only while the ellipsis hides part of it.
	assert.Contains(t, string(script), `? (el.scrollWidth > el.clientWidth ? el.getAttribute('data-full') : '')`)
}

// A boosted page whose CSS or JS changed (a deploy) loads in full: a body
// swap would keep the old stylesheets and scripts in <head>.
func TestBoostedNavigationPicksUpNewAssets(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(support.RelativePath, "public/ui/app.js"))
	assert.Nil(t, err)
	assert.Contains(t, string(script), `if (verb === 'get' && xhr && xhr.status === 200 && assetsChanged(xhr.responseText)) {`)
	assert.Contains(t, string(script), `w.location.assign(xhr.responseURL || w.location.href);`)
}
