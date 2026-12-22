package unit

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/goravel/framework/facades"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type SettingsServiceTestSuite struct {
	suite.Suite
	settings *services.SettingsService
}

func TestSettingsServiceTestSuite(t *testing.T) {
	suite.Run(t, new(SettingsServiceTestSuite))
}

func (s *SettingsServiceTestSuite) SetupTest() {
	s.settings = services.NewSettingsService()
	s.truncate()
}

func (s *SettingsServiceTestSuite) truncate() {
	tests.RequireTestDatabase()
	_, _ = facades.Orm().Query().Table("settings").Where("1 = 1").Delete()
	services.ForgetSettingsCache()
}

func (s *SettingsServiceTestSuite) set(key, value string) {
	s.Nil(facades.Orm().Query().Create(&models.Setting{Key: key, Value: models.JSON(`"` + value + `"`), Group: "app"}))
	services.ForgetSettingsCache()
}

func (s *SettingsServiceTestSuite) TestDefaultsWhenRowsMissing() {
	// Falls back to APP_NAME (config app.name), whatever the local .env sets.
	s.Equal(facades.Config().GetString("app.name"), s.settings.String(nil, "app.name"))
	s.Equal("en", s.settings.String(nil, "app.default_locale"))
	s.True(s.settings.Bool(nil, "auth.signup_enabled"))
	s.False(s.settings.Bool(nil, "app.maintenance"))
	s.False(s.settings.Bool(nil, "security.require_admin_2fa"))
}

func (s *SettingsServiceTestSuite) TestTypedGettersReadRows() {
	s.set("app.name", "Goravel Dashboard")
	s.set("app.maintenance", "true")

	s.Equal("Goravel Dashboard", s.settings.String(nil, "app.name"))
	s.True(s.settings.Bool(nil, "app.maintenance"))
}

func (s *SettingsServiceTestSuite) TestUnknownKeysRejected() {
	errors := s.settings.Update(map[string]string{"db.password": "secret"})

	s.Contains(errors, "db.password")
	s.Equal(int64(0), s.count())
}

func (s *SettingsServiceTestSuite) TestValidation() {
	s.NotEmpty(s.settings.Update(map[string]string{"app.name": ""})["app.name"])
	s.NotEmpty(s.settings.Update(map[string]string{"app.support_email": "nope"})["app.support_email"])
	s.NotEmpty(s.settings.Update(map[string]string{"app.default_locale": "fr"})["app.default_locale"])
	s.NotEmpty(s.settings.Update(map[string]string{"auth.signup_enabled": "yes"})["auth.signup_enabled"])
	s.Empty(s.settings.Update(map[string]string{"app.support_email": ""}))
}

func (s *SettingsServiceTestSuite) TestUpdatePersistsAndReadsBack() {
	errors := s.settings.Update(map[string]string{
		"app.name":            "New Name",
		"auth.signup_enabled": "false",
		"app.maintenance":     "true",
	})

	s.Empty(errors)
	s.Equal("New Name", s.settings.String(nil, "app.name"))
	s.False(s.settings.Bool(nil, "auth.signup_enabled"))
	s.True(s.settings.Bool(nil, "app.maintenance"))
	s.Equal(int64(3), s.count())
}

func (s *SettingsServiceTestSuite) count() int64 {
	count, _ := facades.Orm().Query().Table("settings").Count()

	return count
}
