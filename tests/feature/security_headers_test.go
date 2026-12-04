package feature

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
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
		csp := headers.Get("Content-Security-Policy")
		s.Contains(csp, "frame-ancestors 'none'", uri)
		s.Contains(csp, "object-src 'none'", uri)
		s.Regexp(`script-src 'self' 'sha256-[A-Za-z0-9+/]+=' 'unsafe-eval' https://challenges\.cloudflare\.com;`, csp, uri)
		s.NotContains(csp, "script-src 'self' 'unsafe-inline'", uri)
		s.Equal("nosniff", headers.Get("X-Content-Type-Options"), uri)
		s.Equal("same-origin", headers.Get("Referrer-Policy"), uri)
	}
}

// Every response carries a request id: the proxy's when it looks like one,
// a fresh one otherwise (it ties a report to its log line).
func (s *SecurityHeadersTestSuite) TestRequestID() {
	res, err := s.Http(s.T()).Get("/login")
	s.Nil(err)
	s.Regexp(`^[0-9a-f]{24}$`, res.Headers().Get("X-Request-Id"))

	res, err = s.Http(s.T()).WithHeader("X-Request-Id", "lb-7f3a9c21e0").Get("/up")
	s.Nil(err)
	s.Equal("lb-7f3a9c21e0", res.Headers().Get("X-Request-Id"))

	res, err = s.Http(s.T()).WithHeader("X-Request-Id", "<script>").Get("/up")
	s.Nil(err)
	s.Regexp(`^[0-9a-f]{24}$`, res.Headers().Get("X-Request-Id"))
}

// Every inline script a page renders is allowed by its hash, and nothing
// else inline is: a changed script without a matching hash would not run.
func (s *SecurityHeadersTestSuite) TestInlineScriptsMatchTheirHashes() {
	res, err := s.Http(s.T()).Get("/login")
	s.Require().Nil(err)
	csp := res.Headers().Get("Content-Security-Policy")
	scripts := regexp.MustCompile(`<script>(.*?)</script>`).FindAllStringSubmatch(s.Content(res), -1)
	s.NotEmpty(scripts)
	for _, script := range scripts {
		sum := sha256.Sum256([]byte(script[1]))
		s.Contains(csp, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
}
