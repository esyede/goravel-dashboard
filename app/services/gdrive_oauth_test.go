package services

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The connect URL carries the OAuth client, state and PKCE challenge; the
// exchange trades the callback code for the stored refresh token.
func TestGDriveOAuth(t *testing.T) {
	auth := GDriveAuthURL("cid", "https://app.test/cb", "st-1", "ch-1")
	assert.Contains(t, auth, "client_id=cid")
	assert.Contains(t, auth, "state=st-1")
	assert.Contains(t, auth, "code_challenge_method=S256")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		assert.Equal(t, "authorization_code", r.Form.Get("grant_type"))
		assert.Equal(t, "ver-1", r.Form.Get("code_verifier"))
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt-1"}`))
	}))
	t.Cleanup(server.Close)
	old := GDriveTokenURL
	GDriveTokenURL = server.URL
	t.Cleanup(func() { GDriveTokenURL = old })

	refresh, err := GDriveExchange("cid", "sec", "https://app.test/cb", "code-1", "ver-1")
	assert.NoError(t, err)
	assert.Equal(t, "rt-1", refresh)
}
