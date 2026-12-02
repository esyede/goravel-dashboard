package feature

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

type SecurityHeadersTestSuite struct {
	tests.FeatureSuite
}

func TestSecurityHeadersTestSuite(t *testing.T) {
	suite.Run(t, new(SecurityHeadersTestSuite))
}

func (s *SecurityHeadersTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// Every response forbids framing (clickjacking), sniffing and cross-site
// Referer leaks of token URLs.
func (s *SecurityHeadersTestSuite) TestHardeningHeadersOnEveryResponse() {
	for _, uri := range []string{"/login", "/no-such-page", "/up"} {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)
		headers := res.Headers()
		s.Equal("DENY", headers.Get("X-Frame-Options"), uri)
		s.Equal("frame-ancestors 'none'", headers.Get("Content-Security-Policy"), uri)
		s.Equal("nosniff", headers.Get("X-Content-Type-Options"), uri)
		s.Equal("same-origin", headers.Get("Referrer-Policy"), uri)
	}
}
