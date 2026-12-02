package unit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"goravel/app/jobs"
)

// The dev mail driver stores each mail as a standalone HTML file; the name
// is portable and a second mail never overwrites the first.
func TestStoreDevMail(t *testing.T) {
	dir := t.TempDir()
	first, err := jobs.StoreDevMail(dir, "Admin@saas.test", "Your login link", "<html>one</html>")
	assert.NoError(t, err)
	content, err := os.ReadFile(first)
	assert.NoError(t, err)
	assert.Equal(t, "<html>one</html>", string(content))
	assert.True(t, strings.Contains(filepath.Base(first), "admin-saas-test"))
	assert.True(t, strings.HasSuffix(first, ".html"))

	second, err := jobs.StoreDevMail(dir, "Admin@saas.test", "Your login link", "<html>two</html>")
	assert.NoError(t, err)
	assert.NotEqual(t, first, second)
}
