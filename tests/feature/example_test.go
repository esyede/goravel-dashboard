package feature

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

type ExampleTestSuite struct {
	tests.FeatureSuite
}

func TestExampleTestSuite(t *testing.T) {
	suite.Run(t, new(ExampleTestSuite))
}

// SetupTest will run before each test in the suite.
func (s *ExampleTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// TearDownTest will run after each test in the suite.
func (s *ExampleTestSuite) TearDownTest() {
}

func (s *ExampleTestSuite) TestRootShowsPublicLandingPage() {
	res, err := s.Http(s.T()).Get("/")
	s.Nil(err)
	res.AssertOk()
	s.Contains(s.Content(res), "A workspace for your whole team")
}
