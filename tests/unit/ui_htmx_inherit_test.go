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
