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

// Run seeds the M5-4 demo dataset: demo user, 2 teams with members holding
// varied permission flags (D11), one pending invitation (I4) and 3 projects.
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

	// Team 1: demo owns it; members with mixed flags (D11).
	acme, err := teams.CreateTeam(demo, "Acme Inc")
	if err != nil {
		return fmt.Errorf("seed team acme: %w", err)
	}
	s.member(acme, budi, services.Permissions{ManageProjects: true})
	s.member(acme, citra, services.Permissions{})

	for _, project := range []struct{ name, description string }{
		{"Website", "Marketing site and blog."},
		{"Mobile App", "iOS and Android client."},
	} {
		if _, err := projects.Create(demo, acme, project.name, project.description); err != nil {
			return fmt.Errorf("seed project %s: %w", project.name, err)
		}
	}

	// Team 2: Budi owns it, demo is a regular member; one pending invitation.
	side, err := teams.CreateTeam(budi, "Side Project")
	if err != nil {
		return fmt.Errorf("seed team side project: %w", err)
	}
	s.member(side, demo, services.Permissions{ManageProjects: true, ManageMembers: true})
	s.member(side, dimas, services.Permissions{ManageSettings: true})

	if _, err := projects.Create(budi, side, "Internal Tools", "Automation for the team."); err != nil {
		return fmt.Errorf("seed project internal tools: %w", err)
	}

	if _, err := invitations.Invite(budi, side, "newbie@saas.test", services.Permissions{ManageProjects: true}); err != nil {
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

// member attaches a member with explicit permission flags (D11).
func (s *DatabaseSeeder) member(team *models.Team, user *models.User, permissions services.Permissions) {
	if err := facades.Orm().Query().Create(&models.TeamUser{
		TeamID:      team.ID,
		UserID:      user.ID,
		Permissions: services.PermissionsJSON(permissions),
	}); err != nil {
		facades.Log().Error(fmt.Sprintf("seed member %s: %v", user.Email, err))
	}
}
