package unit

import (
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/assert"

	"goravel/app/support"
	_ "goravel/tests"
)

// HSTS and Secure cookies follow APP_URL, which lives at http.url (there is
// no app.url key: reading it always gave "" and left both off).
func TestServesHTTPSFollowsAppURL(t *testing.T) {
	original := facades.Config().GetString("http.url")
	defer facades.Config().Add("http.url", original)

	facades.Config().Add("http.url", "https://app.example.com/")
	assert.True(t, support.ServesHTTPS())
	assert.Equal(t, "https://app.example.com", support.AppURL())
	assert.Equal(t, "https://app.example.com/login/magic/abc", support.Link("/login/magic/", "abc"))

	facades.Config().Add("http.url", "http://localhost:3000")
	assert.False(t, support.ServesHTTPS())
}
