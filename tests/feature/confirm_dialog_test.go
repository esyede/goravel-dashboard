package feature

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

type ConfirmDialogTestSuite struct {
	tests.FeatureSuite
}

func TestConfirmDialogTestSuite(t *testing.T) {
	suite.Run(t, new(ConfirmDialogTestSuite))
}

func (s *ConfirmDialogTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// Every page carries the confirmation dialog hx-confirm opens, with its
// default title and button in the page's language.
func (s *ConfirmDialogTestSuite) TestEveryLayoutHasTheDialog() {
	s.User("Ayu", "ayu@example.com")
	member := s.MemberLogin("ayu@example.com")
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	for name, body := range map[string]string{
		"guest":  s.Content(s.Get(nil, "/login")),
		"member": s.Content(s.Get(member, "/settings/profile")),
		"admin":  s.Content(s.Get(admin, "/admin/logs")),
	} {
		s.Contains(body, `id="ask-modal"`, name)
		s.Contains(body, `data-title="Are you sure?"`, name)
		s.Contains(body, `data-label="Continue"`, name)
	}
}
