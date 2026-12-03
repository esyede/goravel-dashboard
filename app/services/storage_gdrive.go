package services

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goravel/framework/contracts/filesystem"
)

// Google Drive as a filesystem disk ("gdrive"): a Google service account
// that may write one Drive folder — share the folder with the service
// account's e-mail in Google Drive (a Shared Drive works too). The
// credentials come from Settings › Features › Backup (GDRIVE_* environment
// variables as the fallback). Drive "folders" only hold names, so every
// call walks the key's segments to resolve IDs first.
//
// The core carries the API; gdriveDisk is the filesystem.Driver and
// gdriveStream the StreamDisk side (their PutFile signatures clash, so one
// type cannot be both).

const gdriveFolderMime = "application/vnd.google-apps.folder"

// GDriveTokenURL, GDriveAPIURL and GDriveUploadURL are Google's endpoints;
// tests point them at a fake server.
var (
	GDriveTokenURL  = "https://oauth2.googleapis.com/token"
	GDriveAPIURL    = "https://www.googleapis.com/drive/v3"
	GDriveUploadURL = "https://www.googleapis.com/upload/drive/v3"
	gdriveHTTP      = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 30 * time.Second}}
)

// gdriveCredentials is one Google service account (its JSON key file's
// client_email and private_key) plus the folder the archives go to.
type gdriveCredentials struct {
	ClientEmail string
	PrivateKey  string
	FolderID    string
}

// gdriveSettings reads the credentials; they are read per call, so a
// change needs no restart.
func gdriveSettings() gdriveCredentials {
	settings := NewSettingsService()

	return gdriveCredentials{
		ClientEmail: settings.String(nil, "gdrive.client_email"),
		PrivateKey:  settings.String(nil, "gdrive.private_key"),
		FolderID:    settings.String(nil, "gdrive.folder_id"),
	}
}

// gdriveAuth caches the bearer token across the clones of one disk.
type gdriveAuth struct {
	mu     sync.Mutex
	token  string
	expiry time.Time
}

type gdriveCore struct {
	ctx    context.Context
	creds  func() gdriveCredentials
	auth   *gdriveAuth
	token  string
	api    string
	upload string
}

// NewGDrive is the "gdrive" disk (config/filesystems.go).
func NewGDrive() (filesystem.Driver, error) {
	return &gdriveDisk{newGDriveCore(gdriveSettings)}, nil
}

// newGDriveStream is the disk's streaming side (StreamAdapters).
func newGDriveStream(string) (StreamDisk, error) {
	return &gdriveStream{newGDriveCore(gdriveSettings)}, nil
}

// newGDriveWith is NewGDrive against a given account and endpoints (tests).
func newGDriveWith(creds gdriveCredentials, tokenURL, apiURL, uploadURL string) *gdriveCore {
	core := newGDriveCore(func() gdriveCredentials { return creds })
	core.token, core.api, core.upload = tokenURL, apiURL, uploadURL

	return core
}

func newGDriveCore(creds func() gdriveCredentials) *gdriveCore {
	return &gdriveCore{
		ctx: context.Background(), creds: creds, auth: &gdriveAuth{},
		token: GDriveTokenURL, api: GDriveAPIURL, upload: GDriveUploadURL,
	}
}

// gdriveEntry is one Drive file or folder.
type gdriveEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
	Size     string `json:"size"`
	Modified string `json:"modifiedTime"`
}

func (r gdriveEntry) size() int64 {
	n, _ := strconv.ParseInt(r.Size, 10, 64)

	return n
}

func (r gdriveEntry) isFolder() bool {
	return r.MimeType == gdriveFolderMime
}

// assertion signs the service account's JWT grant (RS256, stdlib only).
func (r *gdriveCore) assertion(creds gdriveCredentials, now time.Time) (string, error) {
	// The JSON key file keeps the PEM on one line with \n escapes; accept
	// it pasted as-is.
	raw := strings.ReplaceAll(creds.PrivateKey, `\n`, "\n")
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return "", errors.New("gdrive: private key is not PEM")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return "", fmt.Errorf("gdrive: private key: %w", err)
		}
		var ok bool
		if key, ok = parsed.(*rsa.PrivateKey); !ok {
			return "", errors.New("gdrive: private key is not RSA")
		}
	}
	encode := func(v any) string {
		raw, _ := json.Marshal(v)

		return base64.RawURLEncoding.EncodeToString(raw)
	}
	unsigned := encode(map[string]string{"alg": "RS256", "typ": "JWT"}) + "." + encode(map[string]any{
		"iss":   creds.ClientEmail,
		"scope": "https://www.googleapis.com/auth/drive",
		"aud":   r.token,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	sum := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}

	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// accessToken exchanges the JWT for a bearer token, cached until expiry.
func (r *gdriveCore) accessToken(creds gdriveCredentials) (string, error) {
	r.auth.mu.Lock()
	defer r.auth.mu.Unlock()
	if r.auth.token != "" && time.Now().Before(r.auth.expiry.Add(-time.Minute)) {
		return r.auth.token, nil
	}
	assertion, err := r.assertion(creds, time.Now())
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(r.ctx, http.MethodPost, r.token, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := gdriveHTTP.Do(req) // plain request: send() would re-enter the token lock
	if err != nil {
		return "", fmt.Errorf("gdrive: token: %w", err)
	}
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		resp.Body.Close()

		return "", fmt.Errorf("gdrive: token: %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("gdrive: token response: %w", err)
	}
	if out.AccessToken == "" {
		return "", errors.New("gdrive: token response has no access_token")
	}
	r.auth.token = out.AccessToken
	r.auth.expiry = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)

	return r.auth.token, nil
}

// send runs one API request; a 401 refreshes the token once and replays.
func (r *gdriveCore) send(method, url string, body io.ReadSeeker, contentType string, retry bool) (*http.Response, error) {
	token, err := r.accessToken(r.creds())
	if err != nil {
		return nil, err
	}
	if body != nil {
		if _, err := body.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(r.ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := gdriveHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gdrive: %s: %w", method, err)
	}
	if resp.StatusCode < 400 {
		return resp, nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && retry {
		r.auth.mu.Lock()
		r.auth.token = ""
		r.auth.mu.Unlock()

		return r.send(method, url, body, contentType, false)
	}

	return nil, fmt.Errorf("gdrive: %s %s: %s: %s", method, url, resp.Status, strings.TrimSpace(string(raw)))
}

// call is send with the JSON answer decoded into out.
func (r *gdriveCore) call(method, url string, body io.ReadSeeker, contentType string, out any) error {
	resp, err := r.send(method, url, body, contentType, true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

// children lists one folder's direct children.
func (r *gdriveCore) children(parent string) ([]gdriveEntry, error) {
	query := fmt.Sprintf("'%s' in parents and trashed = false", strings.ReplaceAll(parent, "'", "\\'"))
	out := []gdriveEntry{}
	for page := ""; ; {
		target := r.api + "/files?q=" + url.QueryEscape(query) +
			"&fields=nextPageToken,files(id,name,mimeType,size,modifiedTime)&pageSize=1000&supportsAllDrives=true"
		if page != "" {
			target += "&pageToken=" + url.QueryEscape(page)
		}
		var body struct {
			Files         []gdriveEntry `json:"files"`
			NextPageToken string        `json:"nextPageToken"`
		}
		if err := r.call(http.MethodGet, target, nil, "", &body); err != nil {
			return nil, err
		}
		out = append(out, body.Files...)
		if body.NextPageToken == "" {
			return out, nil
		}
		page = body.NextPageToken
	}
}

// find is one child by name; the zero entry when it is not there.
func (r *gdriveCore) find(parent, name string) (gdriveEntry, error) {
	list, err := r.children(parent)
	if err != nil {
		return gdriveEntry{}, err
	}
	for _, entry := range list {
		if entry.Name == name {
			return entry, nil
		}
	}

	return gdriveEntry{}, nil
}

// root is the configured folder; everything lives below it.
func (r *gdriveCore) root() (string, error) {
	creds := r.creds()
	if creds.FolderID == "" {
		return "", errors.New("gdrive: no folder configured")
	}

	return creds.FolderID, nil
}

// resolve walks a key from the root folder: the entry plus its parent
// folder, errUploadMissing when any segment is missing.
func (r *gdriveCore) resolve(key string) (gdriveEntry, string, error) {
	parent, err := r.root()
	if err != nil {
		return gdriveEntry{}, "", err
	}
	var entry gdriveEntry
	for _, segment := range splitKey(key) {
		found, err := r.find(parent, segment)
		if err != nil {
			return gdriveEntry{}, "", err
		}
		if found.ID == "" {
			return gdriveEntry{}, parent, errUploadMissing
		}
		entry, parent = found, found.ID
	}

	return entry, parent, nil
}

// resolveParent is a key's parent folder plus its base name; create makes
// the missing folders on the way.
func (r *gdriveCore) resolveParent(key string, create bool) (string, string, error) {
	parent, err := r.root()
	if err != nil {
		return "", "", err
	}
	segments := splitKey(key)
	for _, segment := range segments[:len(segments)-1] {
		found, err := r.find(parent, segment)
		if err != nil {
			return "", "", err
		}
		if found.ID == "" {
			if !create {
				return "", "", errUploadMissing
			}
			if found, err = r.mkdir(parent, segment); err != nil {
				return "", "", err
			}
		}
		parent = found.ID
	}

	return parent, segments[len(segments)-1], nil
}

// mkdir makes one folder inside parent.
func (r *gdriveCore) mkdir(parent, name string) (gdriveEntry, error) {
	meta, _ := json.Marshal(map[string]any{"name": name, "mimeType": gdriveFolderMime, "parents": []string{parent}})
	var entry gdriveEntry
	err := r.call(http.MethodPost, r.api+"/files?supportsAllDrives=true",
		bytes.NewReader(meta), "application/json; charset=UTF-8", &entry)

	return entry, err
}

// splitKey splits a key into its segments (no empty ones).
func splitKey(key string) []string {
	segments := []string{}
	for _, segment := range strings.Split(strings.Trim(key, "/"), "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}

	return segments
}

// putMultipart uploads content in one request (small files).
func (r *gdriveCore) putMultipart(parent, name, content string) error {
	meta, _ := json.Marshal(map[string]any{"name": name, "parents": []string{parent}})
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(map[string][]string{"Content-Type": {"application/json; charset=UTF-8"}})
	if err != nil {
		return err
	}
	if _, err := part.Write(meta); err != nil {
		return err
	}
	part, err = writer.CreatePart(map[string][]string{"Content-Type": {"application/octet-stream"}})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(part, content); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	return r.call(http.MethodPost, r.upload+"/files?uploadType=multipart&supportsAllDrives=true",
		bytes.NewReader(body.Bytes()), "multipart/related; boundary="+writer.Boundary(), nil)
}

// putStream uploads a local file in one PUT of the resumable session
// (streamed: the file is never read whole).
func (r *gdriveCore) putStream(parent, name string, file *os.File, size int64) error {
	meta, _ := json.Marshal(map[string]any{"name": name, "parents": []string{parent}})
	resp, err := r.send(http.MethodPost, r.upload+"/files?uploadType=resumable&supportsAllDrives=true",
		bytes.NewReader(meta), "application/json; charset=UTF-8", true)
	if err != nil {
		return err
	}
	resp.Body.Close()
	location := resp.Header.Get("Location")
	if location == "" {
		return errors.New("gdrive: resumable upload has no session URL")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(r.ctx, http.MethodPut, location, io.LimitReader(file, size))
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", size-1, size))
	answer, err := gdriveHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("gdrive: upload: %w", err)
	}
	defer answer.Body.Close()
	if answer.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(answer.Body, 2048))

		return fmt.Errorf("gdrive: upload: %s: %s", answer.Status, strings.TrimSpace(string(raw)))
	}

	return nil
}

// put stores content under key, replacing an earlier file of that name.
func (r *gdriveCore) put(key, content string, file *os.File, size int64) error {
	parent, name, err := r.resolveParent(key, true)
	if err != nil {
		return err
	}
	old, err := r.find(parent, name)
	if err != nil {
		return err
	}
	if old.ID != "" {
		if err := r.deleteID(old.ID); err != nil {
			return err
		}
	}
	if file != nil {
		return r.putStream(parent, name, file, size)
	}

	return r.putMultipart(parent, name, content)
}

func (r *gdriveCore) deleteID(id string) error {
	return r.call(http.MethodDelete, r.api+"/files/"+id+"?supportsAllDrives=true", nil, "", nil)
}

// download streams a file's bytes with its size.
func (r *gdriveCore) download(key string) (io.ReadCloser, int64, error) {
	entry, _, err := r.resolve(key)
	if err != nil {
		return nil, 0, err
	}
	resp, err := r.send(http.MethodGet, r.api+"/files/"+entry.ID+"?alt=media&supportsAllDrives=true", nil, "", true)
	if err != nil {
		return nil, 0, err
	}

	return resp.Body, entry.size(), nil
}

// walk collects every file or folder below dir, keys with the dir prefix.
func (r *gdriveCore) walk(dir string, folders bool) ([]string, error) {
	entry, _, err := r.resolve(dir)
	if err != nil {
		return nil, err
	}
	type node struct {
		key string
		id  string
	}
	out := []string{}
	queue := []node{{dir, entry.ID}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		list, err := r.children(current.id)
		if err != nil {
			return nil, err
		}
		for _, child := range list {
			key := path.Join(current.key, child.Name)
			if child.isFolder() {
				if folders {
					out = append(out, key)
				}
				queue = append(queue, node{key, child.ID})
				continue
			}
			if !folders {
				out = append(out, key)
			}
		}
	}

	return out, nil
}

// ---- filesystem.Driver ------------------------------------------------------

type gdriveDisk struct {
	*gdriveCore
}

func (r *gdriveDisk) AllDirectories(dir string) ([]string, error) {
	return r.walk(dir, true)
}

func (r *gdriveDisk) AllFiles(dir string) ([]string, error) {
	return r.walk(dir, false)
}

func (r *gdriveDisk) Copy(oldFile, newFile string) error {
	entry, _, err := r.resolve(oldFile)
	if err != nil {
		return err
	}
	parent, name, err := r.resolveParent(newFile, true)
	if err != nil {
		return err
	}
	meta, _ := json.Marshal(map[string]any{"name": name, "parents": []string{parent}})

	return r.call(http.MethodPost, r.api+"/files/"+entry.ID+"/copy?supportsAllDrives=true",
		bytes.NewReader(meta), "application/json; charset=UTF-8", nil)
}

func (r *gdriveDisk) Delete(files ...string) error {
	var failed error
	for _, file := range files {
		entry, _, err := r.resolve(file)
		if err != nil {
			if errors.Is(err, errUploadMissing) {
				continue // deleting a missing file is not a failure
			}
			failed = errors.Join(failed, err)
			continue
		}
		failed = errors.Join(failed, r.deleteID(entry.ID))
	}

	return failed
}

// DeleteDirectory deletes a folder with everything in it (a lone folder
// delete would orphan its children in Drive).
func (r *gdriveDisk) DeleteDirectory(dir string) error {
	entry, _, err := r.resolve(dir)
	if err != nil {
		return err
	}
	list, err := r.children(entry.ID)
	if err != nil {
		return err
	}
	for _, child := range list {
		if child.isFolder() {
			err = errors.Join(err, r.DeleteDirectory(path.Join(dir, child.Name)))
			continue
		}
		err = errors.Join(err, r.deleteID(child.ID))
	}

	return errors.Join(err, r.deleteID(entry.ID))
}

func (r *gdriveDisk) Directories(dir string) ([]string, error) {
	entry, _, err := r.resolve(dir)
	if err != nil {
		return nil, err
	}
	list, err := r.children(entry.ID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, child := range list {
		if child.isFolder() {
			out = append(out, child.Name)
		}
	}

	return out, nil
}

func (r *gdriveDisk) Exists(file string) bool {
	entry, _, err := r.resolve(file)

	return err == nil && entry.ID != ""
}

func (r *gdriveDisk) Files(dir string) ([]string, error) {
	entry, _, err := r.resolve(dir)
	if err != nil {
		return nil, err
	}
	list, err := r.children(entry.ID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, child := range list {
		if !child.isFolder() {
			out = append(out, child.Name)
		}
	}

	return out, nil
}

func (r *gdriveDisk) Get(file string) (string, error) {
	raw, err := r.GetBytes(file)

	return string(raw), err
}

func (r *gdriveDisk) GetBytes(file string) ([]byte, error) {
	body, _, err := r.download(file)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	return io.ReadAll(body)
}

func (r *gdriveDisk) LastModified(file string) (time.Time, error) {
	entry, _, err := r.resolve(file)
	if err != nil {
		return time.Time{}, err
	}

	return time.Parse(time.RFC3339, entry.Modified)
}

func (r *gdriveDisk) MakeDirectory(dir string) error {
	parent, name, err := r.resolveParent(dir, true)
	if err != nil {
		return err
	}
	found, err := r.find(parent, name)
	if err != nil || found.ID != "" {
		return err
	}
	_, err = r.mkdir(parent, name)

	return err
}

func (r *gdriveDisk) MimeType(file string) (string, error) {
	entry, _, err := r.resolve(file)
	if err != nil {
		return "", err
	}

	return entry.MimeType, nil
}

func (r *gdriveDisk) Missing(file string) bool {
	return !r.Exists(file)
}

func (r *gdriveDisk) Move(oldFile, newFile string) error {
	entry, oldParent, err := r.resolve(oldFile)
	if err != nil {
		return err
	}
	parent, name, err := r.resolveParent(newFile, true)
	if err != nil {
		return err
	}
	meta, _ := json.Marshal(map[string]any{"name": name})
	target := r.api + "/files/" + entry.ID + "?supportsAllDrives=true"
	if parent != oldParent {
		target += "&addParents=" + url.QueryEscape(parent) + "&removeParents=" + url.QueryEscape(oldParent)
	}

	return r.call(http.MethodPatch, target, bytes.NewReader(meta), "application/json; charset=UTF-8", nil)
}

// Path is the key: Drive has no local path.
func (r *gdriveDisk) Path(file string) string {
	return file
}

func (r *gdriveDisk) Put(file, content string) error {
	return r.put(file, content, nil, 0)
}

func (r *gdriveDisk) PutFile(dir string, source filesystem.File) (string, error) {
	return r.PutFileAs(dir, source, source.HashName())
}

func (r *gdriveDisk) PutFileAs(dir string, source filesystem.File, name string) (string, error) {
	file, err := os.Open(source.File())
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	key := path.Join(dir, name)

	return key, r.put(key, "", file, info.Size())
}

func (r *gdriveDisk) Size(file string) (int64, error) {
	entry, _, err := r.resolve(file)
	if err != nil {
		return 0, err
	}

	return entry.size(), nil
}

// TemporaryUrl is not supported: a service account's files are not shared
// with the admin's browser, so the app streams the download instead.
func (r *gdriveDisk) TemporaryUrl(string, time.Time) (string, error) {
	return "", errors.New("gdrive: no temporary URLs")
}

func (r *gdriveDisk) WithContext(ctx context.Context) filesystem.Driver {
	clone := *r
	clone.gdriveCore = &gdriveCore{ctx: ctx, creds: r.creds, auth: r.auth,
		token: r.token, api: r.api, upload: r.upload}

	return &clone
}

// Url is empty: Drive serves no public URLs for these files.
func (r *gdriveDisk) Url(string) string {
	return ""
}

// ---- StreamDisk (storage_stream.go) -----------------------------------------

// gdriveStream is the disk's streaming side; its PutFile signature clashes
// with the driver's, so it is its own type over the same core.
type gdriveStream struct {
	*gdriveCore
}

// Open streams a file's bytes with its size.
func (r *gdriveStream) Open(key string) (io.ReadCloser, int64, error) {
	return r.download(key)
}

// PutFile streams a local file into Drive (the backup archives).
func (r *gdriveStream) PutFile(key string, file *os.File, size int64) error {
	return r.put(key, "", file, size)
}
