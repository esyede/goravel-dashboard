package feature

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

type CompressTestSuite struct {
	tests.FeatureSuite
}

func TestCompressTestSuite(t *testing.T) {
	suite.Run(t, new(CompressTestSuite))
}

func (s *CompressTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// Pages and assets are encoded for clients that accept it, with Vary so
// caches keep the encodings apart; others get the plain body.
func (s *CompressTestSuite) TestResponsesAreCompressed() {
	for _, path := range []string{"/login", "/ui/vendor/htmx-2.0.11.min.js"} {
		for encoding, want := range map[string]string{"br": "br", "gzip": "gzip", "": ""} {
			req := s.Http(s.T())
			if encoding != "" {
				req = req.WithHeader("Accept-Encoding", encoding)
			}
			res, err := req.Get(path)
			s.Require().Nil(err)
			res.AssertOk()
			s.Equal(want, res.Headers().Get("Content-Encoding"), path+" "+encoding)
			s.Contains(res.Headers().Get("Vary"), "Accept-Encoding", path)
		}
	}
}

// Tiny bodies are not worth encoding.
func (s *CompressTestSuite) TestSmallBodiesStayPlain() {
	res, err := s.Http(s.T()).WithHeader("Accept-Encoding", "br").Get("/up")
	s.Require().Nil(err)
	res.AssertOk()
	s.Empty(res.Headers().Get("Content-Encoding"))
}
