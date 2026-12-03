package services

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A fake Drive (token endpoint + files API) over an in-memory tree, so the
// gdrive disk is tested end to end without Google.

type fakeDriveFile struct {
	id, name, parent, mime, content string
}

type fakeDrive struct {
	t     *testing.T
	files map[string]*fakeDriveFile
	next  int
}

func (f *fakeDrive) add(name, parent, mime, content string) *fakeDriveFile {
	f.next++
	file := &fakeDriveFile{id: "id" + strconv.Itoa(f.next), name: name, parent: parent, mime: mime, content: content}
	f.files[file.id] = file

	return file
}

func (f *fakeDrive) children(parent string) []*fakeDriveFile {
	out := []*fakeDriveFile{}
	for _, file := range f.files {
		if file.parent == parent {
			out = append(out, file)
		}
	}

	return out
}

func (f *fakeDrive) entry(file *fakeDriveFile) map[string]any {
	return map[string]any{
		"id": file.id, "name": file.name, "mimeType": file.mime,
		"size": strconv.Itoa(len(file.content)), "modifiedTime": time.Now().UTC().Format(time.RFC3339),
	}
}

func (f *fakeDrive) serve(t *testing.T) *httptest.Server {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			_ = r.ParseForm()
			assert.Equal(t, "refresh_token", r.Form.Get("grant_type"))
			assert.Equal(t, "rt-1", r.Form.Get("refresh_token"))
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
		case r.URL.Path == "/api/files":
			f.listOrCreate(w, r)
		case r.URL.Path == "/upload/files":
			f.upload(w, r)
		case strings.HasPrefix(r.URL.Path, "/upload/session/"):
			body, _ := io.ReadAll(r.Body)
			file := f.files[r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]]
			file.content = string(body)
			_ = json.NewEncoder(w).Encode(f.entry(file))
		case strings.HasPrefix(r.URL.Path, "/api/files/"):
			f.one(w, r)
		default:
			http.NotFound(w, r)
		}
	}))

	return server
}

func (f *fakeDrive) listOrCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var meta struct {
			Name     string   `json:"name"`
			MimeType string   `json:"mimeType"`
			Parents  []string `json:"parents"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &meta)
		file := f.add(meta.Name, meta.Parents[0], meta.MimeType, "")
		_ = json.NewEncoder(w).Encode(f.entry(file))

		return
	}
	query := r.URL.Query().Get("q")
	parent := regexp.MustCompile(`'([^']+)' in parents`).FindStringSubmatch(query)[1]
	files := []map[string]any{}
	for _, file := range f.children(parent) {
		files = append(files, f.entry(file))
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"files": files})
}

func (f *fakeDrive) upload(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("uploadType") == "resumable" {
		raw, _ := io.ReadAll(r.Body)
		var meta struct {
			Name    string   `json:"name"`
			Parents []string `json:"parents"`
		}
		_ = json.Unmarshal(raw, &meta)
		file := f.add(meta.Name, meta.Parents[0], "application/octet-stream", "")
		w.Header().Set("Location", "http://"+r.Host+"/upload/session/"+file.id)

		return
	}
	boundary := strings.TrimPrefix(r.Header.Get("Content-Type"), "multipart/related; boundary=")
	reader := multipart.NewReader(r.Body, boundary)
	meta := map[string]any{}
	content := ""
	for part, err := reader.NextPart(); err == nil; part, err = reader.NextPart() {
		raw, _ := io.ReadAll(part)
		if part.Header.Get("Content-Type") == "application/json; charset=UTF-8" {
			_ = json.Unmarshal(raw, &meta)
			continue
		}
		content = string(raw)
	}
	parents := meta["parents"].([]any)
	f.add(meta["name"].(string), parents[0].(string), "application/octet-stream", content)
}

func (f *fakeDrive) one(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	file, ok := f.files[id]
	if !ok {
		http.NotFound(w, r)

		return
	}
	switch r.Method {
	case http.MethodDelete:
		delete(f.files, id)
	case http.MethodGet:
		_, _ = io.WriteString(w, file.content)
	default: // PATCH (move) is not exercised
		http.NotFound(w, r)
	}
}

func gdriveTestDisk(t *testing.T) (*gdriveDisk, *gdriveStream, *fakeDrive, *httptest.Server) {
	fake := &fakeDrive{files: map[string]*fakeDriveFile{}}
	folder := fake.add("backups", "root", gdriveFolderMime, "")
	server := fake.serve(t)
	t.Cleanup(server.Close)
	creds := gdriveCredentials{ClientID: "cid", ClientSecret: "sec", RefreshToken: "rt-1", FolderID: folder.id}
	core := newGDriveWith(creds, server.URL+"/token", server.URL+"/api", server.URL+"/upload")

	return &gdriveDisk{core}, &gdriveStream{core}, fake, server
}

// The disk round-trips a key through Put, Exists, Get, Files, Size and
// Delete, making the missing folders on the way.
func TestGDriveRoundTrip(t *testing.T) {
	disk, _, _, _ := gdriveTestDisk(t)

	assert.False(t, disk.Exists("backups/a.zip"))
	assert.NoError(t, disk.Put("backups/a.zip", "one"))
	assert.True(t, disk.Exists("backups/a.zip"))
	content, err := disk.GetBytes("backups/a.zip")
	assert.NoError(t, err)
	assert.Equal(t, "one", string(content))
	files, err := disk.Files("backups")
	assert.NoError(t, err)
	assert.Equal(t, []string{"a.zip"}, files)
	size, err := disk.Size("backups/a.zip")
	assert.NoError(t, err)
	assert.Equal(t, int64(3), size)

	assert.NoError(t, disk.Put("backups/a.zip", "two")) // replaces, no duplicate
	content, _ = disk.GetBytes("backups/a.zip")
	assert.Equal(t, "two", string(content))

	assert.NoError(t, disk.Delete("backups/a.zip", "backups/never-there.zip"))
	assert.False(t, disk.Exists("backups/a.zip"))
}

// The streaming side (what the backups use) stores a local file and reads
// it back; a missing key is errUploadMissing.
func TestGDriveStream(t *testing.T) {
	_, stream, _, _ := gdriveTestDisk(t)
	local := filepath.Join(t.TempDir(), "archive.zip")
	assert.NoError(t, os.WriteFile(local, []byte("payload"), 0o600))

	file, err := os.Open(local)
	assert.NoError(t, err)
	defer file.Close()
	assert.NoError(t, stream.PutFile("backups/archive.zip", file, 7))

	body, size, err := stream.Open("backups/archive.zip")
	assert.NoError(t, err)
	defer body.Close()
	raw, _ := io.ReadAll(body)
	assert.Equal(t, int64(7), size)
	assert.Equal(t, "payload", string(raw))

	_, _, err = stream.Open("backups/missing.zip")
	assert.ErrorIs(t, err, errUploadMissing)
}

// Without a configured folder the archives go to a "Backups" folder the
// app creates in My Drive.
func TestGDriveAppFolder(t *testing.T) {
	_, _, fake, server := gdriveTestDisk(t)
	core := newGDriveWith(gdriveCredentials{ClientID: "cid", ClientSecret: "sec", RefreshToken: "rt-1"},
		server.URL+"/token", server.URL+"/api", server.URL+"/upload")
	disk := &gdriveDisk{core}

	assert.NoError(t, disk.Put("x.zip", "v"))
	content, err := disk.GetBytes("x.zip")
	assert.NoError(t, err)
	assert.Equal(t, "v", string(content))
	found := false
	for _, file := range fake.children("root") {
		found = found || (file.name == "Backups" && file.mime == gdriveFolderMime)
	}
	assert.True(t, found)
}
