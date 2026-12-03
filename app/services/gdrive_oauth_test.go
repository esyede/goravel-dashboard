package services

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The consent URL carries the client, the loopback redirect, the state and
// the PKCE challenge; the exchange trades the pasted code for the refresh
// token.
func TestGDriveOAuth(t *testing.T) {
	auth := GDriveAuthURL("cid", "st-1", "ch-1")
	assert.Contains(t, auth, "client_id=cid")
	assert.Contains(t, auth, "redirect_uri=http%3A%2F%2F127.0.0.1")
	assert.Contains(t, auth, "state=st-1")
	assert.Contains(t, auth, "code_challenge_method=S256")
	assert.Contains(t, auth, "select_account")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		assert.Equal(t, "authorization_code", r.Form.Get("grant_type"))
		assert.Equal(t, "ver-1", r.Form.Get("code_verifier"))
		assert.Equal(t, GDriveRedirect, r.Form.Get("redirect_uri"))
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt-1"}`))
	}))
	t.Cleanup(server.Close)
	old := GDriveTokenURL
	GDriveTokenURL = server.URL
	t.Cleanup(func() { GDriveTokenURL = old })

	refresh, err := GDriveExchange("cid", "sec", "code-1", "ver-1")
	assert.NoError(t, err)
	assert.Equal(t, "rt-1", refresh)
}

// The pasted address gives its code and state; anything else is refused.
func TestGDriveParseRedirect(t *testing.T) {
	code, state, err := GDriveParseRedirect("  http://127.0.0.1/?state=st-1&code=4/0Ab-x&scope=https://www.googleapis.com/auth/drive.file \n")
	assert.NoError(t, err)
	assert.Equal(t, "4/0Ab-x", code)
	assert.Equal(t, "st-1", state)

	_, _, err = GDriveParseRedirect("http://127.0.0.1/?error=access_denied&state=st-1")
	assert.ErrorIs(t, err, ErrGDriveDenied)
	for _, bad := range []string{"", "4/0Ab-x", "http://127.0.0.1/?state=st-1", "http://127.0.0.1/?code=x"} {
		_, _, err = GDriveParseRedirect(bad)
		assert.ErrorIs(t, err, ErrGDriveBadURL, bad)
	}
}
