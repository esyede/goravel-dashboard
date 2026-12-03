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
	"strings"
)

// The Google OAuth dance behind "Connect Google Drive" (Admin → Settings ›
// Features › Backup): the admin authorizes a Google Cloud OAuth client
// once and the app keeps the refresh token (settings, encrypted with
// APP_KEY). Scope drive.file: only the files the app creates — its backup
// archives.

const gdriveScope = "https://www.googleapis.com/auth/drive.file"

// GDrivePKCE makes a code verifier and its S256 challenge.
func GDrivePKCE() (verifier, challenge string) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	verifier = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))

	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// GDriveState is the random state the callback must echo back (CSRF).
func GDriveState() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)

	return base64.RawURLEncoding.EncodeToString(raw)
}

// GDriveAuthURL is where the Connect button sends the admin.
func GDriveAuthURL(clientID, redirect, state, challenge string) string {
	return "https://accounts.google.com/o/oauth2/auth?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"scope":                 {gdriveScope},
		"state":                 {state},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// GDriveExchange trades the callback code for the refresh token.
func GDriveExchange(clientID, clientSecret, redirect, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {redirect},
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
