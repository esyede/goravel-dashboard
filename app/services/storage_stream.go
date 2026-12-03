package services

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/goravel/framework/facades"
)

// Streaming reads and writes for files too big to hold in memory (backup
// archives). The Goravel disk contract takes and returns whole strings, so
// streaming is an optional side of a disk: a disk whose config names a
// stream adapter ("stream": "s3") is streamed by it, a local disk through
// its path, and any other disk falls back to the contract calls.

// StreamDisk is the streaming side of one disk.
type StreamDisk interface {
	// Open reads key with its size; errUploadMissing if it is not there.
	Open(key string) (io.ReadCloser, int64, error)
	// PutFile stores a local file under key without reading it whole.
	PutFile(key string, file *os.File, size int64) error
}

// StreamAdapters builds the stream side of a disk by its "stream" config.
var StreamAdapters = map[string]func(disk string) (StreamDisk, error){
	"s3":     newS3Stream,
	"gdrive": newGDriveStream,
}

func diskConfig(name, key string) string {
	return facades.Config().GetString("filesystems.disks." + name + "." + key)
}

// streamDisk is the streaming side of the named disk.
func streamDisk(name string) (StreamDisk, error) {
	if fresh, ok := freshDisks[name]; ok {
		return fresh.stream()
	}
	if adapter := StreamAdapters[diskConfig(name, "stream")]; adapter != nil {
		return adapter(name)
	}
	disk, err := Disk(name)
	if err != nil {
		return nil, err
	}
	if diskConfig(name, "driver") == "local" {
		return localStream{disk: disk}, nil
	}

	return contractStream{disk: disk}, nil
}

func openStream(diskName, key string) (io.ReadCloser, int64, error) {
	stream, err := streamDisk(diskName)
	if err != nil {
		return nil, 0, err
	}

	return stream.Open(key)
}

func putFileStream(diskName, key, path string) error {
	stream, err := streamDisk(diskName)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}

	return stream.PutFile(key, file, info.Size())
}

// localStream works on the files under a local disk's root.
type localStream struct {
	disk interface{ Path(string) string }
}

func (r localStream) Open(key string) (io.ReadCloser, int64, error) {
	file, err := os.Open(r.disk.Path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, errUploadMissing
	}
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}

	return file, info.Size(), nil
}

// PutFile copies to a temp name and renames: key never holds half a file.
func (r localStream) PutFile(key string, file *os.File, _ int64) error {
	target := r.disk.Path(key)
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	partial := target + ".partial"
	out, err := os.OpenFile(partial, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, file); err != nil {
		_ = out.Close()
		_ = os.Remove(partial)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(partial)
		return err
	}
	if err := os.Rename(partial, target); err != nil {
		_ = os.Remove(partial)
		return err
	}

	return nil
}

// contractStream is any other disk, through the Goravel contract: the file
// is held in memory once.
type contractStream struct {
	disk interface {
		GetBytes(string) ([]byte, error)
		Missing(string) bool
		Put(string, string) error
	}
}

func (r contractStream) Open(key string) (io.ReadCloser, int64, error) {
	data, err := r.disk.GetBytes(key)
	if err != nil {
		if r.disk.Missing(key) {
			return nil, 0, errUploadMissing
		}
		return nil, 0, err
	}

	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), nil
}

func (r contractStream) PutFile(key string, file *os.File, _ int64) error {
	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}

	return r.disk.Put(key, string(data))
}
