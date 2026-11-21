package feature

import (
	"os"
	"path/filepath"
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
