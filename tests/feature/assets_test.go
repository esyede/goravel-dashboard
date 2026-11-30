package feature

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/goravel/framework/support"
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

// Built assets must be served from /build in production mode. The fiber
// driver rebuilds its router on every GlobalMiddleware call, so a Static route
// registered too early disappears and every page renders without CSS/JS.
func (s *AssetsTestSuite) TestBuildDirectoryIsServed() {
	manifest := filepath.Join(support.RelativePath, "public", "build", "manifest.json")
	if _, err := os.Stat(manifest); err != nil {
		s.T().Skip("public/build missing: run npm run build first")
	}

	res, err := s.Http(s.T()).Get("/build/manifest.json")
	s.Nil(err)
	res.AssertOk()
}

// Every built file name carries a content hash, is cached as immutable and
// is served without a session cookie.
func (s *AssetsTestSuite) TestHashedAssetsAreImmutable() {
	raw, err := os.ReadFile(filepath.Join(support.RelativePath, "public", "build", "manifest.json"))
	if err != nil {
		s.T().Skip("public/build missing: run npm run build first")
	}

	var manifest map[string]struct {
		File string `json:"file"`
	}
	s.Nil(json.Unmarshal(raw, &manifest))

	hashed := regexp.MustCompile(`^assets/[A-Za-z0-9_.]+-[A-Za-z0-9_-]{8}\.(js|css)$`)
	entry := manifest["resources/js/app.js"].File
	s.Regexp(hashed, entry)
	s.Regexp(hashed, manifest["resources/css/app.css"].File)

	res, err := s.Http(s.T()).Get("/build/" + entry)
	s.Nil(err)
	res.AssertOk()
	s.Equal("public, max-age=31536000, immutable", res.Headers().Get("Cache-Control"))
	s.Empty(res.Headers().Get("Set-Cookie"))
}
