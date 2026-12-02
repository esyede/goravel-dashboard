package unit

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/goravel/framework/support"
	"github.com/stretchr/testify/assert"
)

// Every "fa-*" icon the templates use must exist in the vendored AdminLTE
// Lite stylesheet (icons are CSS masks; an unknown name renders a blank box).
func TestTemplateIconsExist(t *testing.T) {
	root := support.RelativePath
	css, err := os.ReadFile(filepath.Join(root, "public/ui/vendor/adminlte-2.0.0/adminlte.min.css"))
	assert.Nil(t, err)
	// Project additions (same mask-icon technique) live in app.css.
	extra, err := os.ReadFile(filepath.Join(root, "public/ui/app.css"))
	assert.Nil(t, err)
	css = append(css, extra...)

	defined := map[string]bool{}
	for _, match := range regexp.MustCompile(`\.fa-([a-z0-9-]+)`).FindAllStringSubmatch(string(css), -1) {
		defined[match[1]] = true
	}

	// fa-<name> in class strings, plus icon names passed to components
	// (LinkButton/EmptyState/KPI/Modal/navItem take a bare name).
	used := regexp.MustCompile(`fa-([a-z0-9-]+)` +
		`|Icon: "([a-z0-9-]+)"` + // KPIProps / ModalProps
		`|@LinkButton\([^\n]*?, "[^"]*", "([a-z0-9-]+)",` + // href, class, icon
		`|@EmptyState\("([a-z0-9-]+)"` +
		`|p\.item\([^\n]*?, "[a-z_.]+", "([a-z0-9-]+)"\)`) // nav items
	files, err := filepath.Glob(filepath.Join(root, "app/views/*.templ"))
	assert.Nil(t, err)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		assert.Nil(t, err)
		for _, match := range used.FindAllStringSubmatch(string(raw), -1) {
			name := strings.Join(match[1:], "")
			if name == "" || strings.HasSuffix(name, "-") {
				continue // "fa-" + variable
			}
			assert.True(t, defined[name], "%s: icon fa-%s is not in AdminLTE Lite", filepath.Base(file), name)
		}
	}
}

// x-cloak only hides anything with the [x-cloak] rule: without it, closed
// panels and selection boxes flash on every load.
func TestXCloakRuleExists(t *testing.T) {
	css, err := os.ReadFile(filepath.Join("..", "..", "public/ui/app.css"))
	assert.Nil(t, err)
	assert.Regexp(t, `\[x-cloak\]\s*\{\s*display:\s*none\s*!important`, string(css))
}
