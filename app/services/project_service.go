package services

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

var ErrProjectNotFound = errors.New("project.not_found")

// ErrProjectLimit: the team already has the maximum number of projects
// (admin setting limits.team_projects).
var ErrProjectLimit = errors.New("project.limit_reached")

// ProjectService owns the team-scoped project rules (D6, §5 matrix).
type ProjectService struct {
}

func NewProjectService() *ProjectService {
	return &ProjectService{}
}

// Projects lists the team's projects; every query filters team_id (D6).
func (r *ProjectService) Projects(team *models.Team) []models.Project {
	var projects []models.Project
	if err := facades.Orm().Query().Where("team_id", team.ID).OrderBy("id").Get(&projects); err != nil {
		return []models.Project{}
	}

	return projects
}

// Find loads a project inside the team only — a foreign id is a 404 (D6).
func (r *ProjectService) Find(team *models.Team, id string) (*models.Project, error) {
	var project models.Project
	if err := facades.Orm().Query().Where("team_id", team.ID).Where("id", id).FirstOrFail(&project); err != nil {
		return nil, ErrProjectNotFound
	}

	return &project, nil
}

// Create writes a project (manage_projects, §5); reads stay open to all members.
func (r *ProjectService) Create(actor *models.User, team *models.Team, name, description string) (*models.Project, error) {
	if !Allows(AbilityManageProjects, team, actor) {
		return nil, ErrTeamForbidden
	}

	if _, _, full := r.Usage(team); full {
		return nil, ErrProjectLimit
	}

	project := models.Project{TeamID: team.ID, Name: name, Description: &description}
	if err := facades.Orm().Query().Create(&project); err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}

	return &project, nil
}

// Usage is the team's project count, the limit (0 = unlimited) and whether
// the team is at or above it.
func (r *ProjectService) Usage(team *models.Team) (int64, int, bool) {
	count, _ := facades.Orm().Query().Model(&models.Project{}).Where("team_id", team.ID).Count()
	limit := TeamProjectLimit()

	return count, limit, limit > 0 && count >= int64(limit)
}

// Update edits a project (manage_projects, §5).
func (r *ProjectService) Update(actor *models.User, team *models.Team, project *models.Project, name, description string) error {
	if !Allows(AbilityManageProjects, team, actor) {
		return ErrTeamForbidden
	}
	if project.TeamID != team.ID {
		return ErrProjectNotFound
	}

	project.Name = name
	project.Description = &description
	if err := facades.Orm().Query().Save(project); err != nil {
		return fmt.Errorf("update project: %w", err)
	}

	return nil
}

// Delete removes a project (manage_projects, §5).
func (r *ProjectService) Delete(actor *models.User, team *models.Team, project *models.Project) error {
	if !Allows(AbilityManageProjects, team, actor) {
		return ErrTeamForbidden
	}
	if project.TeamID != team.ID {
		return ErrProjectNotFound
	}

	if _, err := facades.Orm().Query().Where("id", project.ID).Where("team_id", team.ID).Delete(&models.Project{}); err != nil {
		return fmt.Errorf("delete project: %w", err)
	}

	return nil
}
