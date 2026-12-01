package seeders

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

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
// every role (D11), and one pending invitation (I4). Each user
// belongs to a single team (D3).
func (s *DatabaseSeeder) Run() error {
	teams := services.NewTeamService()
	invitations := services.NewInvitationService()

	// Platform admin (D8: created only by the seeder or `artisan admin:create`).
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
	}

	s.member(acme, budi, services.RoleAdmin)
	s.member(acme, citra, services.RoleEditor)
	s.member(acme, dimas, services.RoleViewer)

	if _, err := invitations.Invite(demo, acme, "newbie@saas.test", services.RoleEditor); err != nil && err != services.ErrInvitationPending {
		return fmt.Errorf("seed invitation: %w", err)
	}

	if err := s.content(); err != nil {
		return err
	}

	if err := s.plans(); err != nil {
		return err
	}

	if err := s.channels(); err != nil {
		return err
	}

	return nil
}

// content seeds two banners and a few news articles (D22, D23), once.
func (s *DatabaseSeeder) content() error {
	if count, _ := facades.Orm().Query().Model(&models.Banner{}).Count(); count == 0 {
		banners := services.NewBannerService()
		for i, colors := range [][2]color.RGBA{
			{{R: 37, G: 99, B: 235, A: 255}, {R: 124, G: 58, B: 237, A: 255}},
			{{R: 13, G: 148, B: 136, A: 255}, {R: 37, G: 99, B: 235, A: 255}},
		} {
			input := services.BannerInput{Title: fmt.Sprintf("Demo banner %d", i+1), SortOrder: i, Active: true, Image: gradientPNG(colors[0], colors[1])}
			if i == 0 {
				input.LinkURL = "/news"
			}
			if _, err := banners.Create(input); err != nil {
				return fmt.Errorf("seed banner: %w", err)
			}
		}
	}

	if count, _ := facades.Orm().Query().Model(&models.News{}).Count(); count == 0 {
		news := services.NewNewsService()
		articles := []struct {
			title, body string
			daysAgo     int
		}{
			{"Welcome to the new dashboard", "Dear members,\n\nThe dashboard now shows announcements and the latest news right where you start your day.\n\nThank you for being with us.", 1},
			{"Scheduled maintenance this weekend", "Dear members,\n\nWe will upgrade our servers on Saturday between 01:00 and 03:00 UTC. The app may be unavailable for a few minutes during that window.\n\nNo action is needed on your side.", 4},
			{"Two-factor authentication is available", "Dear members,\n\nYou can now protect your account with an authenticator app. Open Account → Security to switch it on.", 9},
			{"New: sign-in alerts for unknown devices", "Dear members,\n\nWhen your account is used from a browser you have never used before, we send you an email with a link to sign that device out.", 16},
		}
		for _, article := range articles {
			at := carbon.Now().SubDays(article.daysAgo).ToDateTimeString()
			input := services.NewsInput{Title: article.title, Body: article.body, Publish: true, PublishedAt: at[:10] + "T" + at[11:16]}
			if _, err := news.Create(nil, input); err != nil {
				return fmt.Errorf("seed news: %w", err)
			}
		}
	}

	return nil
}

// plans seeds demo billing plans (D25), once. Billing itself stays off
// until an admin switches it on.
func (s *DatabaseSeeder) plans() error {
	if count, _ := facades.Orm().Query().Model(&models.Plan{}).Count(); count > 0 {
		return nil
	}
	plans := services.NewPlanService()
	for _, input := range []services.PlanInput{
		{Code: "free", Name: "Free", Description: "For getting started.", Active: true, Default: true,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 2}, Allows: map[string]bool{services.FeatureAPI: false}}},
		{Code: "pro", Name: "Pro", Description: "For growing teams.", PriceMonthly: 99000, PriceYearly: 990000, SortOrder: 1, Active: true,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 10}, Allows: map[string]bool{services.FeatureAPI: true}}},
		{Code: "business", Name: "Business", Description: "For larger teams with integrations.", PriceMonthly: 299000, PriceYearly: 2990000, SortOrder: 2, Active: true,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 50}, Allows: map[string]bool{services.FeatureAPI: true}}},
	} {
		if _, err := plans.Create(input); err != nil {
			return fmt.Errorf("seed plan %s: %w", input.Code, err)
		}
	}

	return nil
}

// channels seeds TriPay's standard channels (limits and expiry from the
// TriPay docs; fees are typical values — check your merchant dashboard or
// use "Import from TriPay"), once.
func (s *DatabaseSeeder) channels() error {
	if count, _ := facades.Orm().Query().Model(&models.PaymentChannel{}).Count(); count > 0 {
		return nil
	}
	type demo struct {
		code, name, group string
		flat              uint64
		percent           string
		min, max          uint64
		expMin, expMax    int
	}
	rows := []demo{
		{"BRIVA", "BRI Virtual Account", "Virtual Account", 4250, "0", 10000, 10000000, 60, 4320},
		{"BNIVA", "BNI Virtual Account", "Virtual Account", 4250, "0", 10000, 10000000, 60, 4320},
		{"MANDIRIVA", "Mandiri Virtual Account", "Virtual Account", 4250, "0", 10000, 10000000, 60, 4320},
		{"BCAVA", "BCA Virtual Account", "Virtual Account", 5500, "0", 10000, 10000000, 15, 4320},
		{"PERMATAVA", "Permata Virtual Account", "Virtual Account", 4250, "0", 10000, 10000000, 60, 4320},
		{"QRIS", "QRIS", "QRIS", 750, "0.70", 1000, 5000000, 10, 60},
		{"ALFAMART", "Alfamart", "Convenience Store", 3500, "0", 10000, 2500000, 60, 4320},
		{"INDOMARET", "Indomaret", "Convenience Store", 3500, "0", 10000, 2500000, 60, 4320},
		{"OVO", "OVO", "E-Wallet", 0, "3", 1000, 2000000, 0, 0},
		{"DANA", "DANA", "E-Wallet", 0, "3", 1000, 2000000, 0, 0},
		{"SHOPEEPAY", "ShopeePay", "E-Wallet", 0, "3", 1000, 2000000, 0, 0},
	}
	channels := services.NewChannelService()
	for i, row := range rows {
		if _, err := channels.Create(services.ChannelInput{
			Code: row.code, Name: row.name, Group: row.group, Gateway: "tripay", GatewayCode: row.code,
			FeeFlat: row.flat, FeePercent: row.percent, MinAmount: row.min, MaxAmount: row.max,
			ExpiryMin: row.expMin, ExpiryMax: row.expMax, SortOrder: i, Active: true,
		}); err != nil {
			return fmt.Errorf("seed channel %s: %w", row.code, err)
		}
	}

	return nil
}

// gradientPNG draws a 1200×500 diagonal gradient (a placeholder banner).
func gradientPNG(from, to color.RGBA) []byte {
	const w, h = 1200, 500
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	mix := func(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			t := (float64(x)/w + float64(y)/h) / 2
			img.SetRGBA(x, y, color.RGBA{R: mix(from.R, to.R, t), G: mix(from.G, to.G, t), B: mix(from.B, to.B, t), A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)

	return buf.Bytes()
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
