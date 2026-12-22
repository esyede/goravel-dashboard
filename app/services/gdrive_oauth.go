package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/goravel/framework/facades"
)

// The Google OAuth dance behind "Connect Google Drive" (Admin → Settings ›
// Features › Backup), the way aaPanel does it: the admin opens Google's
// consent screen, picks the account, and Google sends the browser to
// GDriveRedirect, a loopback address that does not load; the admin pastes
// that address back into the form and the app trades its code for the
// refresh token. The OAuth client is a "Desktop app" one, so it needs no
// redirect URL per domain and one client serves every installation of the
// app. The client is the developer's (GDRIVE_CLIENT_* or the panel); the
// token lives in the settings table (encrypted with APP_KEY), so the
// connection moves with the database. Scope drive.file: only the files the
// app creates — its backups.

const (
	gdriveScope = "https://www.googleapis.com/auth/drive.file"
	// GDriveRedirect is the loopback redirect of Desktop app clients.
	GDriveRedirect = "http://127.0.0.1"
)

// GDriveClientID and GDriveClientSecret are the built-in OAuth client, used
// while the panel has none (set at build time:
// -ldflags "-X goravel/app/services.GDriveClientID=…").
var (
	GDriveClientID     = ""
	GDriveClientSecret = ""
)

var (
	ErrGDriveNoClient  = errors.New("ui.features.gdrive_client_missing")
	ErrGDriveBadURL    = errors.New("ui.features.gdrive_url_invalid")
	ErrGDriveDenied    = errors.New("ui.features.gdrive_denied")
	ErrGDriveState     = errors.New("ui.features.gdrive_state_invalid")
	ErrGDriveExchange  = errors.New("ui.features.gdrive_connect_failed")
	gdriveFolderStrips = regexp.MustCompile(`[^a-z0-9]+`)
)

// GDriveClient is the OAuth client: the panel's, else GDRIVE_CLIENT_*, else
// the built-in one.
func GDriveClient() (id, secret string) {
	settings := NewSettingsService()
	if id = settings.String(nil, "gdrive.oauth_client_id"); id != "" {
		return id, settings.String(nil, "gdrive.oauth_client_secret")
	}

	return GDriveClientID, GDriveClientSecret
}

// GDrivePKCE makes a code verifier and its S256 challenge.
func GDrivePKCE() (verifier, challenge string) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	verifier = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))

	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// GDriveState is the random state the pasted address must carry back (CSRF).
func GDriveState() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)

	return base64.RawURLEncoding.EncodeToString(raw)
}

// GDriveAuthURL is Google's consent screen; select_account lets the admin
// pick which Google account holds the backups.
func GDriveAuthURL(clientID, state, challenge string) string {
	return "https://accounts.google.com/o/oauth2/auth?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {GDriveRedirect},
		"scope":                 {gdriveScope},
		"state":                 {state},
		"access_type":           {"offline"},
		"prompt":                {"select_account consent"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// GDriveParseRedirect reads the code and state from the pasted address.
func GDriveParseRedirect(raw string) (code, state string, err error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return "", "", ErrGDriveBadURL
	}
	query := parsed.Query()
	if query.Get("error") != "" {
		return "", "", ErrGDriveDenied
	}
	if query.Get("code") == "" || query.Get("state") == "" {
		return "", "", ErrGDriveBadURL
	}

	return query.Get("code"), query.Get("state"), nil
}

// GDriveExchange trades the code for the refresh token.
func GDriveExchange(clientID, clientSecret, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {GDriveRedirect},
		"code_verifier": {verifier},
	}
	resp, err := gdriveHTTP.PostForm(GDriveTokenURL, form)
	if err != nil {
		return "", fmt.Errorf("gdrive: token exchange: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("gdrive: token exchange: %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	var out struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("gdrive: token exchange: %w", err)
	}
	if out.RefreshToken == "" {
		return "", errors.New("gdrive: Google sent no refresh token — remove the app under your Google account's third-party access and connect again")
	}

	return out.RefreshToken, nil
}

// GDriveFolderName is the folder the app makes in My Drive: the app name
// as a slug, e.g. "goravel_dashboard_backup".
func GDriveFolderName() string {
	slug := strings.Trim(gdriveFolderStrips.ReplaceAllString(strings.ToLower(NewSettingsService().String(nil, "app.name")), "_"), "_")
	if slug == "" {
		slug = "app"
	}

	return slug + "_backup"
}

// GDriveConnect finishes "Connect Google Drive": it trades the code, makes
// (or finds) the backup folder in the account, then switches backups on
// with Google Drive as their disk. It returns the folder's name.
func GDriveConnect(code, verifier string) (string, error) {
	id, secret := GDriveClient()
	if id == "" {
		return "", ErrGDriveNoClient
	}
	refresh, err := GDriveExchange(id, secret, code, verifier)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("gdrive connect: %v", err))
		return "", ErrGDriveExchange
	}
	creds := gdriveSettings()
	creds.RefreshToken, creds.FolderID = refresh, ""
	folder, err := newGDriveCore(func() gdriveCredentials { return creds }).root()
	if err != nil {
		facades.Log().Error(fmt.Sprintf("gdrive connect: backup folder: %v", err))
		return "", ErrGDriveExchange
	}
	// Made now, while nothing else writes: Drive allows two folders of one
	// name, and a backup and a disk test both making it later would split
	// the archives between them.
	creds.FolderID = folder
	if _, _, err := newGDriveCore(func() gdriveCredentials { return creds }).resolveParent(BackupBlobFolder+"/.keep", true); err != nil {
		facades.Log().Error(fmt.Sprintf("gdrive connect: backup folders: %v", err))
		return "", ErrGDriveExchange
	}
	if errs := NewSettingsService().Update(map[string]string{
		"gdrive.refresh_token":           refresh,
		"gdrive.folder_id":               folder,
		"backup.disk":                    "gdrive",
		FeatureSettingKey(FeatureBackup): "true",
	}); len(errs) > 0 {
		return "", fmt.Errorf("gdrive connect: save: %v", errs)
	}

	return GDriveFolderName(), nil
}

// GDriveDisconnect forgets the account and its folder (the grant itself is
// revoked in the Google account's third-party access).
func GDriveDisconnect() error {
	if errs := NewSettingsService().Update(map[string]string{"gdrive.refresh_token": ClearSecret, "gdrive.folder_id": ""}); len(errs) > 0 {
		return fmt.Errorf("gdrive disconnect: %v", errs)
	}

	return nil
}
