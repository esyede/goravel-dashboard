package seeders

import (
	"fmt"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
)

type DatabaseSeeder struct {
}

// Signature The name and signature of the seeder.
func (s *DatabaseSeeder) Signature() string {
	return "DatabaseSeeder"
}

// Run seeds the M5-4 demo dataset: demo user owning one team with members in
// every role (D11), one pending invitation (I4) and 2 projects. Each user
// belongs to a single team (D3).
func (s *DatabaseSeeder) Run() error {
	teams := services.NewTeamService()
	projects := services.NewProjectService()
	invitations := services.NewInvitationService()

	// Platform admin (D8: created only by seeder, admin:create or /admin/admins).
	s.admin("Root", "admin@saas.test")

	demo := s.user("Demo", "demo@saas.test")
	budi := s.user("Budi", "budi@saas.test")
	citra := s.user("Citra", "citra@saas.test")
	dimas := s.user("Dimas", "dimas@saas.test")

	acme := services.TeamOf(demo)
	if acme == nil {
		created, err := teams.CreateTeam(demo, "Acme Inc")
		if err != nil {
			return fmt.Errorf("seed team acme: %w", err)
		}
		acme = created

		for _, project := range []struct{ name, description string }{
			{"Website", "Marketing site and blog."},
			{"Mobile App", "iOS and Android client."},
		} {
			if _, err := projects.Create(demo, acme, project.name, project.description); err != nil {
				return fmt.Errorf("seed project %s: %w", project.name, err)
			}
		}
	}

	s.member(acme, budi, services.RoleAdmin)
	s.member(acme, citra, services.RoleEditor)
	s.member(acme, dimas, services.RoleViewer)

	if _, err := invitations.Invite(demo, acme, "newbie@saas.test", services.RoleEditor); err != nil && err != services.ErrInvitationPending {
		return fmt.Errorf("seed invitation: %w", err)
	}

	return nil
}

// user returns the user with that email, creating it on first seed.
func (s *DatabaseSeeder) user(name, email string) *models.User {
	var user models.User
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&user); err == nil {
		return &user
	}

	user = models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	if err := facades.Orm().Query().Create(&user); err != nil {
		facades.Log().Error(fmt.Sprintf("seed user %s: %v", email, err))
	}

	return &user
}

// admin returns the admin with that email, creating it on first seed (M6-1).
func (s *DatabaseSeeder) admin(name, email string) *models.Admin {
	var admin models.Admin
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&admin); err == nil {
		return &admin
	}

	admin = models.Admin{Name: name, Email: email, Locale: "en"}
	if err := facades.Orm().Query().Create(&admin); err != nil {
		facades.Log().Error(fmt.Sprintf("seed admin %s: %v", email, err))
	}

	return &admin
}

// member attaches a member with a role (D11) unless they already hold a team (D3).
func (s *DatabaseSeeder) member(team *models.Team, user *models.User, role string) {
	if services.HasTeam(user) {
		return
	}

	if err := facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   role,
	}); err != nil {
		facades.Log().Error(fmt.Sprintf("seed member %s: %v", user.Email, err))
	}
}
