package support

import (
	"io/fs"
	"os"
	"path/filepath"

	frameworksupport "github.com/goravel/framework/support"
)

// Embedded holds the assets compiled into the binary (wired in main.go).
// Nil in tests and dev without a build tag.
var Embedded fs.FS

// Assets serves lang/, resources/views/ and public/ from disk when the file
// exists (dev), falling back to the embedded copy (single-binary deploy).
var Assets fs.FS = overlay{}

type overlay struct{}

func (overlay) Open(name string) (fs.File, error) {
	if f, err := os.Open(filepath.Join(frameworksupport.RelativePath, name)); err == nil {
		return f, nil
	}

	if Embedded != nil {
		return Embedded.Open(name)
	}

	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
