package seeders

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
)

// articleSpec is a news article of the story; id is known once it is written.
type articleSpec struct {
	title string
	live  *carbon.Carbon // nil = draft; after now = scheduled
	id    uint
}

// planAdmins: the root admin, an operations admin who does the daily work
// (KYC reviews, news) and a former admin who is suspended (D8).
func (d *demo) planAdmins() {
	for _, row := range []struct {
		key, name, email, locale string
		joined, lastLogin        int
		suspended                int // days ago, -1 = active
	}{
		{"root", "Root", "admin@saas.test", "en", 90, 0, -1},
		{"ops", "Sari Operasional", "ops@saas.test", "id", 89, 0, -1},
		{"former", "Bayu Mantan Admin", "former@saas.test", "id", 89, 61, 60},
	} {
		joined := d.ago(row.joined, 8, 30)
		lastLogin := d.ago(row.lastLogin, 8, 55)
		d.at(joined, func() {
			admin := models.Admin{Name: row.name, Email: row.email, Locale: row.locale, EmailVerifiedAt: dt(joined), LastLoginAt: dt(lastLogin)}
			if row.suspended >= 0 {
				admin.SuspendedAt = dt(d.ago(row.suspended, 10, 0))
			}
			d.check(facades.Orm().Query().Create(&admin), "admin "+row.email)
			d.created("admins", admin.ID, joined)
			d.admins[row.key] = &admin
		})
	}
}

// planCatalog: plans (the free default, two on sale, an archived legacy
// plan a team still remembers, D25), payment channels (one switched off for
// maintenance), banners (two live, one off, D22) and news in every state —
// published as text or rich HTML, draft and scheduled (D23).
func (d *demo) planCatalog() {
	for i, input := range []services.PlanInput{
		{Code: "free", Name: "Free", Description: "For getting started.", Active: true, Default: true,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 2}, Allows: map[string]bool{services.FeatureAPI: false}}},
		{Code: "pro", Name: "Pro", Description: "For growing teams.", PriceMonthly: 99000, PriceYearly: 990000, SortOrder: 1, Active: true,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 10}, Allows: map[string]bool{services.FeatureAPI: true}}},
		{Code: "business", Name: "Business", Description: "For larger teams with integrations.", PriceMonthly: 299000, PriceYearly: 2990000, SortOrder: 2, Active: true,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 50}, Allows: map[string]bool{services.FeatureAPI: true}}},
		{Code: "starter", Name: "Starter (legacy)", Description: "No longer sold; kept for teams that had it.", PriceMonthly: 49000, PriceYearly: 490000, SortOrder: 3, Active: false,
			Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitTeamInvites: 5}, Allows: map[string]bool{services.FeatureAPI: false}}},
	} {
		at := d.ago(90, 10, i)
		d.at(at, func() {
			plan, err := services.NewPlanService().Create(input)
			if err != nil {
				d.check(err, "plan "+input.Code)
				return
			}
			d.created("plans", plan.ID, at)
			d.plans[input.Code] = plan
		})
	}

	type channel struct {
		code, name, group, description string
		flat                           uint64
		percent                        string
		min, max                       uint64
		expMin, expMax                 int
		active                         bool
	}
	for i, row := range []channel{
		{"BRIVA", "BRI Virtual Account", "Virtual Account", "", 4250, "0", 10000, 10000000, 60, 4320, true},
		{"BNIVA", "BNI Virtual Account", "Virtual Account", "", 4250, "0", 10000, 10000000, 60, 4320, true},
		{"MANDIRIVA", "Mandiri Virtual Account", "Virtual Account", "", 4250, "0", 10000, 10000000, 60, 4320, true},
		{"BCAVA", "BCA Virtual Account", "Virtual Account", "Paid within 15 minutes or the code expires.", 5500, "0", 10000, 10000000, 15, 4320, true},
		{"PERMATAVA", "Permata Virtual Account", "Virtual Account", "", 4250, "0", 10000, 10000000, 60, 4320, true},
		{"CIMBVA", "CIMB Niaga Virtual Account", "Virtual Account", "Under maintenance by the bank.", 4250, "0", 10000, 10000000, 60, 4320, false},
		{"QRIS", "QRIS", "QRIS", "Scan with any banking or e-wallet app.", 750, "0.70", 1000, 5000000, 10, 60, true},
		{"ALFAMART", "Alfamart", "Convenience Store", "", 3500, "0", 10000, 2500000, 60, 4320, true},
		{"INDOMARET", "Indomaret", "Convenience Store", "", 3500, "0", 10000, 2500000, 60, 4320, true},
		{"OVO", "OVO", "E-Wallet", "", 0, "3", 1000, 2000000, 0, 0, true},
		{"DANA", "DANA", "E-Wallet", "", 0, "3", 1000, 2000000, 0, 0, true},
		{"SHOPEEPAY", "ShopeePay", "E-Wallet", "", 0, "3", 1000, 2000000, 0, 0, true},
	} {
		at := d.ago(88, 11, i)
		d.at(at, func() {
			created, err := services.NewChannelService().Create(services.ChannelInput{
				Code: row.code, Name: row.name, Group: row.group, Description: row.description, Gateway: "tripay", GatewayCode: row.code,
				FeeFlat: row.flat, FeePercent: row.percent, MinAmount: row.min, MaxAmount: row.max,
				ExpiryMin: row.expMin, ExpiryMax: row.expMax, SortOrder: i, Active: row.active,
			})
			if err != nil {
				d.check(err, "channel "+row.code)
				return
			}
			d.created("payment_channels", created.ID, at)
		})
	}

	for i, row := range []struct {
		title, link string
		from, to    color.RGBA
		active      bool
	}{
		{"What's new this month", "/news", color.RGBA{R: 37, G: 99, B: 235, A: 255}, color.RGBA{R: 124, G: 58, B: 237, A: 255}, true},
		{"Verify your identity", "/settings/kyc", color.RGBA{R: 13, G: 148, B: 136, A: 255}, color.RGBA{R: 37, G: 99, B: 235, A: 255}, true},
		{"Year-end promo (ended)", "https://example.com/promo", color.RGBA{R: 220, G: 38, B: 38, A: 255}, color.RGBA{R: 234, G: 179, B: 8, A: 255}, false},
	} {
		at := d.ago(80-i*20, 9, 0)
		d.at(at, func() {
			banner, err := services.NewBannerService().Create(nil, services.BannerInput{Title: row.title, LinkURL: row.link, SortOrder: i, Active: row.active, Image: gradientPNG(row.from, row.to)})
			if err != nil {
				d.check(err, "banner")
				return
			}
			d.created("banners", banner.ID, at)
		})
	}

	for _, row := range []struct {
		title, body, format string
		live                int // published days ago; -N = scheduled N days ahead
		draft               bool
		written             int
	}{
		{"Team roles explained", "Dear members,\n\nOwners can now give each member a role: admin, editor or viewer. Admins manage members and settings; viewers can only look.", "text", 60, false, 61},
		{"How identity verification works", "<h2>Why we verify</h2><p>Verified members get <strong>higher limits</strong> and faster support.</p><h2>What you need</h2><ul><li>A photo of your national ID card, passport or driver's license</li><li>A selfie holding that document</li></ul><p style=\"text-align: center\">Open <a href=\"/settings/kyc\">Account → Identity</a> to start.</p>", "html", 30, false, 31},
		{"New: sign-in alerts for unknown devices", "Dear members,\n\nWhen your account is used from a browser you have never used before, we send you an email with a link to sign that device out.", "text", 16, false, 17},
		{"Two-factor authentication is available", "Dear members,\n\nYou can now protect your account with an authenticator app. Open Account → Security to switch it on.", "text", 9, false, 10},
		{"Scheduled maintenance this weekend", "Dear members,\n\nWe will upgrade our servers on Saturday between 01:00 and 03:00 UTC. The app may be unavailable for a few minutes during that window.\n\nNo action is needed on your side.", "text", 4, false, 5},
		{"Plans and billing are coming", "<p>We are preparing <em>paid plans</em> with more seats and API access. Your current team stays on the free plan until you choose otherwise.</p>", "html", -3, false, 2},
		{"Welcome to the new dashboard", "Dear members,\n\nThe dashboard now shows announcements and the latest news right where you start your day.\n\nThank you for being with us.", "text", 1, false, 2},
		{"Draft: holiday support hours", "Dear members,\n\nDuring the holidays support answers within two working days.", "text", 0, true, 0},
	} {
		spec := &articleSpec{title: row.title}
		if !row.draft {
			spec.live = d.ago(row.live, 9, 0)
			if row.live < 0 {
				spec.live = d.in(-row.live).StartOfDay().AddHours(9)
			}
		}
		d.articles = append(d.articles, spec)
		written := d.ago(row.written, 15, 0)
		d.at(written, func() {
			input := services.NewsInput{Title: row.title, Body: row.body, Format: row.format, Publish: spec.live != nil}
			if spec.live != nil {
				at := spec.live.ToDateTimeString()
				input.PublishedAt = at[:10] + "T" + at[11:16]
			}
			article, err := services.NewNewsService().Create(d.admins["ops"], input)
			if err != nil {
				d.check(err, "news "+row.title)
				return
			}
			spec.id = article.ID
			d.created("news", article.ID, written)
		})
	}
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

// cardPNG draws a placeholder photo: a tinted background with a pale card
// (the ID document) or a pale oval (the selfie).
func cardPNG(tint color.RGBA, selfie bool) []byte {
	w, h := 640, 400
	if selfie {
		w, h = 480, 640
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	pale := color.RGBA{R: 245, G: 245, B: 240, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := tint
			if selfie {
				dx, dy := float64(x-w/2)/150, float64(y-h/2+40)/190
				if dx*dx+dy*dy <= 1 {
					c = pale
				}
			} else if x > 40 && x < w-40 && y > 40 && y < h-40 {
				c = pale
				if y < 100 {
					c = tint
				}
				if x > 70 && x < 230 && y > 130 && y < 330 {
					c = color.RGBA{R: 200, G: 200, B: 195, A: 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)

	return buf.Bytes()
}
