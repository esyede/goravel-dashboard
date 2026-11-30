package feature

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

type AssetsTestSuite struct {
	suite.Suite
	tests.TestCase
}

func TestAssetsTestSuite(t *testing.T) {
	suite.Run(t, new(AssetsTestSuite))
}

// UI assets are served from /ui (embedded in the binary). The fiber driver
// rebuilds its router on every GlobalMiddleware call, so a Static route
// registered too early disappears and every page renders unstyled.
// Versioned URLs are immutable; nothing mints a session cookie.
func (s *AssetsTestSuite) TestUIAssetsAreServedAndCached() {
	for uri, cache := range map[string]string{
		"/ui/app.js?v=abc":                           "public, max-age=31536000, immutable",
		"/ui/vendor/adminlte-2.0.0/adminlte.min.css": "public, max-age=31536000, immutable",
		"/ui/vendor/htmx-2.0.11.min.js":              "public, max-age=31536000, immutable",
		"/ui/app.css":                                "no-cache",
	} {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)
		res.AssertOk()
		s.Equal(cache, res.Headers().Get("Cache-Control"), uri)
		s.Empty(res.Headers().Get("Set-Cookie"), uri)
	}
}
