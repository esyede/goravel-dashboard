package unit

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"goravel/app/support"
)

func TestSessionFilesRoundTripSkipAndExpiry(t *testing.T) {
	dir := t.TempDir()
	store := support.NewSessionFiles(dir, 120)
	id := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN"
	path := filepath.Join(dir, id)

	got, err := store.Read(id)
	assert.Nil(t, err)
	assert.Equal(t, "", got, "unknown session reads empty")

	assert.Nil(t, store.Write(id, `{"a":1}`))
	got, _ = store.Read(id)
	assert.Equal(t, `{"a":1}`, got)

	// Unchanged data is not rewritten; a stale file time is refreshed so
	// an active session keeps sliding.
	old := time.Now().Add(-30 * time.Minute)
	assert.Nil(t, os.Chtimes(path, old, old))
	assert.Nil(t, store.Write(id, `{"a":1}`))
	info, _ := os.Stat(path)
	assert.True(t, info.ModTime().After(old.Add(time.Minute)), "touched")

	// Changed data is written.
	assert.Nil(t, store.Write(id, `{"a":2}`))
	got, _ = store.Read(id)
	assert.Equal(t, `{"a":2}`, got)

	// Idle past the lifetime: reads empty, and GC removes it.
	expired := time.Now().Add(-3 * time.Hour)
	assert.Nil(t, os.Chtimes(path, expired, expired))
	got, _ = store.Read(id)
	assert.Equal(t, "", got)
	assert.Nil(t, store.Gc(120*60))
	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err))

	assert.Nil(t, store.Destroy(id), "destroying a missing session is fine")
}
