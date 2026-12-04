package feature

import (
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// Writes from a request change only their own columns: an account loaded
// at the start of a request must not write back state changed meanwhile.
type StaleWritesTestSuite struct {
	tests.FeatureSuite
}

func TestStaleWritesTestSuite(t *testing.T) {
	suite.Run(t, new(StaleWritesTestSuite))
}

func (s *StaleWritesTestSuite) SetupTest() {
	s.TruncateAllTables()
}

func (s *StaleWritesTestSuite) suspendBehind(user *models.User) {
	_, err := facades.Orm().Query().Table("users").Where("id", user.ID).Update("suspended_at", carbon.NewDateTime(carbon.Now()))
	s.Nil(err)
}

func (s *StaleWritesTestSuite) suspended(id uint) bool {
	var fresh models.User
	s.Require().Nil(facades.Orm().Query().Where("id", id).First(&fresh))
	return fresh.SuspendedAt != nil
}

// A suspension made while a 2FA setup or a profile edit was in flight stays.
func (s *StaleWritesTestSuite) TestSuspensionSurvivesStaleWrites() {
	user := s.User("Ayu", "ayu@example.com") // the copy a request loaded
	s.suspendBehind(user)

	_, _, err := services.NewTwoFactorService().Setup(user, user.Email)
	s.Nil(err)
	s.True(s.suspended(user.ID), "2FA setup")

	s.Nil(services.NewUserService().Update(user, "Ayu Renamed", user.Email, "id"))
	s.True(s.suspended(user.ID), "admin edit")
	var fresh models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).First(&fresh))
	s.Equal("Ayu Renamed", fresh.Name)
	s.Equal("id", fresh.Locale)
	s.NotEmpty(fresh.TOTPSecret, "the 2FA setup is kept too")
}
