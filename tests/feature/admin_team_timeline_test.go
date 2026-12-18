package feature

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/tests"
)

type AdminTeamTimelineTestSuite struct {
	tests.FeatureSuite
}

func TestAdminTeamTimelineTestSuite(t *testing.T) {
	suite.Run(t, new(AdminTeamTimelineTestSuite))
}

func (s *AdminTeamTimelineTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.T().Cleanup(func() { carbon.ClearTestNow() })
}

func (s *AdminTeamTimelineTestSuite) acme() (*models.Team, *models.User) {
	owner := s.User("Olive", "olive@example.com")
	team := models.Team{Name: "Acme", OwnerID: owner.ID}
	s.Require().Nil(facades.Orm().Query().Create(&team))
	s.Require().Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: owner.ID, Role: "owner"}))

	return &team, owner
}

func (s *AdminTeamTimelineTestSuite) log(row models.ActivityLog) {
	s.Require().Nil(facades.Orm().Query().Create(&row))
}

func (s *AdminTeamTimelineTestSuite) TestTheTeamPageTellsWhatHappenedToTheTeam() {
	admin := s.Admin("Root", "root@example.com")
	team, owner := s.acme()
	stranger := s.User("Sam", "sam@example.com")
	other := models.Team{Name: "Other", OwnerID: stranger.ID}
	s.Require().Nil(facades.Orm().Query().Create(&other))

	s.log(models.ActivityLog{ActorType: "user", ActorID: &owner.ID, TeamID: &team.ID, Action: "team.rename"})
	s.log(models.ActivityLog{ActorType: "admin", ActorID: &admin.ID, SubjectType: "team", SubjectID: &team.ID,
		Action: "admin.invoice_marked_paid", Properties: models.JSON(`{"invoice":"INV-202612-0001","reason":"bank transfer"}`)})
	s.log(models.ActivityLog{ActorType: "user", ActorID: &owner.ID, TeamID: &other.ID, Action: "team.delete"})

	now := carbon.NewDateTime(carbon.Now())
	invoice := models.Invoice{Number: "INV-202612-0001", TeamID: &team.ID, PlanID: 1, PlanName: "Pro", Period: "monthly", Kind: "new", Status: "paid", Amount: 50000, PaidAt: now}
	s.Require().Nil(facades.Orm().Query().Create(&invoice))
	for _, outcome := range []string{"opened", "duplicate"} {
		s.Require().Nil(facades.Orm().Query().Create(&models.PaymentEvent{Gateway: "tripay", Source: "callback", InvoiceID: &invoice.ID, Outcome: outcome}))
	}
	for title, url := range map[string]string{
		"Pro is active":      fmt.Sprintf("/teams/%d/billing/invoices/%d", team.ID, invoice.ID),
		"About another team": fmt.Sprintf("/teams/%d0/billing", team.ID),
	} {
		s.Require().Nil(facades.Orm().Query().Create(&models.Notification{UserID: owner.ID, Type: "billing.paid", Title: title,
			Data: models.JSON(fmt.Sprintf(`{"url":%q}`, url))}))
	}

	page := s.Content(s.Get(s.AdminLogin("root@example.com"), fmt.Sprintf("/admin/teams/%d", team.ID)))
	s.Contains(page, `<table class="table table-hover activity-table" data-timeline>`)
	s.Contains(page, `<tr data-event="activity">`)
	s.Contains(page, `<tr data-event="notification">`)
	s.Contains(page, "bank transfer")
	s.Contains(page, "Invoice raised")
	s.Contains(page, "Invoice paid")
	s.Contains(page, `data-outcome="duplicate"`)
	s.NotContains(page, `data-outcome="opened"`)
	s.Contains(page, "Pro is active")
	s.NotContains(page, "About another team")
	s.NotContains(page, "deleted the team")
	s.Contains(page, "data-subscription")
}

func (s *AdminTeamTimelineTestSuite) TestTheTimelinePagesBackInTime() {
	s.Admin("Root", "root@example.com")
	team, owner := s.acme()
	start := carbon.Now().StartOfSecond()
	for i := range 35 {
		carbon.SetTestNow(start.Copy().AddMinutes(i))
		s.log(models.ActivityLog{ActorType: "user", ActorID: &owner.ID, TeamID: &team.ID, Action: "team.rename"})
	}
	carbon.ClearTestNow()
	cookie := s.AdminLogin("root@example.com")

	first := s.Content(s.Get(cookie, fmt.Sprintf("/admin/teams/%d", team.ID)))
	s.Equal(30, strings.Count(first, `data-event="activity"`))
	older := regexp.MustCompile(`href="(/admin/teams/\d+\?before=[^"#]+)`).FindStringSubmatch(first)
	s.Require().Len(older, 2)

	second := s.Content(s.Get(cookie, strings.ReplaceAll(older[1], "&amp;", "&")))
	s.Equal(5, strings.Count(second, `data-event="activity"`))
	s.NotContains(second, "data-older")
	s.Contains(second, "Back to the newest")
}

// Rows written in one request share their second: none is lost or shown
// twice where a page breaks among them.
func (s *AdminTeamTimelineTestSuite) TestEventsOfOneMomentAreNotLostAtAPageBreak() {
	s.Admin("Root", "root@example.com")
	team, owner := s.acme()
	carbon.SetTestNow(carbon.Now().StartOfSecond())
	for range 45 {
		s.log(models.ActivityLog{ActorType: "user", ActorID: &owner.ID, TeamID: &team.ID, Action: "team.rename"})
	}
	carbon.ClearTestNow()
	cookie := s.AdminLogin("root@example.com")

	shown := 0
	url := fmt.Sprintf("/admin/teams/%d", team.ID)
	for range 3 {
		page := s.Content(s.Get(cookie, url))
		shown += strings.Count(page, `data-event="activity"`)
		older := regexp.MustCompile(`href="(/admin/teams/\d+\?before=[^"#]+)`).FindStringSubmatch(page)
		if older == nil {
			break
		}
		url = strings.ReplaceAll(older[1], "&amp;", "&")
	}
	s.Equal(45, shown)
}
