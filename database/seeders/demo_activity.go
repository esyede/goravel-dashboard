package seeders

import (
	"context"
	"encoding/json"
	"fmt"

	translationcontract "github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

// actor is who an activity row is attributed to, from which browser.
type actor struct {
	kind   string
	id     *uint
	ip, ua string
}

func (d *demo) asUser(key string) actor {
	p := d.people[key]
	return actor{kind: "user", id: &d.users[key].ID, ip: p.ip, ua: p.ua}
}

func (d *demo) asAdmin(key string) actor {
	ip := ipAdmin
	if key != "root" {
		ip = "198.51.100.11"
	}
	return actor{kind: "admin", id: &d.admins[key].ID, ip: ip, ua: uaAdmin}
}

// log appends one activity row dated at (the trail is append-only).
func (d *demo) log(who actor, action, subjectType string, subjectID, teamID *uint, props map[string]any, at *carbon.Carbon) {
	if d.err != nil {
		return
	}
	row := models.ActivityLog{ActorType: who.kind, ActorID: copyID(who.id), TeamID: copyID(teamID), Action: action, Category: models.ActivityCategory(action),
		SubjectType: subjectType, SubjectID: copyID(subjectID), IP: who.ip, UserAgent: who.ua, CreatedAt: dt(at)}
	if len(props) > 0 {
		encoded, _ := json.Marshal(props)
		row.Properties = models.JSON(encoded)
	}
	d.check(facades.Orm().Query().Create(&row), "activity "+action)
}

func copyID(id *uint) *uint {
	if id == nil {
		return nil
	}
	value := *id
	return &value
}

// planNews: every published article notified the members who were there
// when it went live (news.published, D23); some of them read it later,
// which records the reader and counts the view.
func (d *demo) planNews() {
	for _, spec := range d.articles {
		if spec.live == nil || spec.live.Gt(d.now) {
			continue
		}
		notified := spec.live.Copy().AddMinutes(1)
		var readers []string
		for _, p := range cast {
			if p.pending || d.joined[p.key].Gt(spec.live) || (p.key == "yusuf" && spec.live.Gt(d.ago(20, 14, 0))) {
				continue
			}
			readers = append(readers, p.key)
			if p.key == "rina" || d.rng.Intn(100) >= 65 {
				continue
			}
			read := notified.Copy().AddMinutes(30 + d.rng.Intn(60*36))
			if read.Gt(d.lastSeen[p.key]) {
				read = d.lastSeen[p.key].Copy()
			}
			if read.Lt(notified) {
				continue
			}
			d.at(read, func() { d.readArticle(spec, p.key, read) })
		}
		d.at(notified, func() { d.announce(spec, readers, notified) })
	}
}

// announce stores news.published for each member, as the news:notify
// command does.
func (d *demo) announce(spec *articleSpec, keys []string, at *carbon.Carbon) {
	article, err := services.NewNewsService().Find(spec.id)
	if err != nil {
		d.check(err, "news "+spec.title)
		return
	}
	data, _ := json.Marshal(map[string]any{"url": fmt.Sprintf("/news/%d", article.ID)})
	body := services.NewsExcerpt(services.NewsRowPlain(article), 120)
	lang := facades.Lang(context.Background())
	for _, key := range keys {
		user := d.users[key]
		if user == nil {
			continue // account deleted since
		}
		title := lang.Get("notification.news.published.title", translationcontract.Option{Locale: user.Locale, Replace: map[string]string{"title": article.Title}})
		row := models.Notification{UserID: user.ID, Type: "news.published", Title: title, Body: body, Data: models.JSON(data), CreatedAt: dt(at)}
		d.check(facades.Orm().Query().Create(&row), "news notification")
		d.stamp("notifications", row.ID, map[string]any{"created_at": dt(at)})
	}
	d.stamp("news", article.ID, map[string]any{"notified_at": dt(at)})
}

// readArticle opens the article: one reader row, one more view, the
// notification read.
func (d *demo) readArticle(spec *articleSpec, key string, at *carbon.Carbon) {
	user := d.users[key]
	article, err := services.NewNewsService().Find(spec.id)
	if user == nil || err != nil || !services.NewNewsService().RecordRead(article, user) {
		return
	}
	_, err = facades.Orm().Query().Table("news_reads").Where("news_id", article.ID).Where("user_id", user.ID).Update("created_at", dt(at))
	d.check(err, "date news read")
	// Matched in Go: LIKE on the data column fails on Postgres (jsonb).
	var rows []models.Notification
	err = facades.Orm().Query().Where("user_id", user.ID).Where("type", "news.published").Find(&rows)
	d.check(err, "read news notification")
	url := fmt.Sprintf("/news/%d", article.ID)
	for _, row := range rows {
		var data struct {
			URL string `json:"url"`
		}
		if json.Unmarshal([]byte(row.Data), &data) != nil || data.URL != url {
			continue
		}
		_, err = facades.Orm().Query().Table("notifications").Where("id", row.ID).Update("read_at", dt(at))
		d.check(err, "read news notification")
	}
}

// planActivity: sign-ins (with their magic links for the last week),
// onboarding, admin work, an impersonation, data exports and an account
// deleted by an admin (its trail is anonymised, I17).
func (d *demo) planActivity() {
	for _, p := range cast {
		joined := d.joinedAt(p.key)
		d.login(p.key, joined)
		if !p.pending {
			at := joined.Copy().AddMinutes(3)
			d.at(at, func() { d.log(d.asUser(p.key), "user.onboarding_completed", "user", &d.users[p.key].ID, nil, nil, at) })
		}
		for day := p.joined - 1; day > p.last; day-- {
			if d.rng.Intn(100) < 30 {
				d.login(p.key, d.ago(day, 7+d.rng.Intn(14), d.rng.Intn(60)))
			}
		}
		if last := d.lastSeen[p.key]; last.Gt(joined.Copy().AddHours(1)) {
			d.login(p.key, last)
		}
	}

	// Magic links still in flight: Budi's is fresh, Kiki's ran out unused.
	d.magicLink("budi", d.now.Copy().SubMinutes(6), false)
	d.magicLink("kiki", d.ago(5, 9, 0), false)

	// Admin sign-ins.
	for _, key := range []string{"root", "ops"} {
		every := map[string]int{"root": 4, "ops": 1}[key]
		for day := 89; day >= 0; day -= every {
			d.adminLogin(key, d.ago(day, 8, 30+d.rng.Intn(25)))
		}
	}
	for day := 89; day > 60; day -= 6 {
		d.adminLogin("former", d.ago(day, 9, 0))
	}

	// Panel work.
	panel := func(admin string, at *carbon.Carbon, action, subjectType, subjectKey string, props map[string]any) {
		d.at(at, func() {
			var subject *uint
			if subjectKey != "" {
				subject = &d.users[subjectKey].ID
			}
			d.log(d.asAdmin(admin), action, subjectType, subject, nil, props, at)
		})
	}
	panel("root", d.ago(89, 9, 0), "admin.settings_changed", "", "", map[string]any{"keys": []string{"app.name", "app.support_email"}})
	panel("root", d.ago(89, 9, 10), "admin.mail_tested", "", "", nil)
	panel("root", d.ago(70, 11, 0), "admin.settings_changed", "", "", map[string]any{"keys": []string{"limits.team_invites"}})
	panel("root", d.ago(50, 16, 0), "admin.feature_toggled", "", "", map[string]any{"feature": "impersonation", "enabled": false})
	panel("root", d.ago(49, 9, 0), "admin.feature_toggled", "", "", map[string]any{"feature": "impersonation", "enabled": true})
	panel("ops", d.ago(30, 15, 0), "admin.log_file_deleted", "", "", map[string]any{"file": "goravel-2026-09-01.log"})
	panel("ops", d.ago(25, 13, 0), "user.exported", "user", "dimas", nil)
	// Root looked into Citra's account as her, fixed her profile, and left.
	panel("root", d.ago(15, 10, 0), "impersonation.start", "user", "citra", nil)
	panel("root", d.ago(15, 10, 6), "impersonation.write", "", "", map[string]any{"method": "PATCH", "path": "/settings/profile"})
	panel("root", d.ago(15, 10, 12), "impersonation.stop", "user", "citra", nil)

	d.at(d.ago(33, 20, 0), func() {
		d.log(d.asUser("budi"), "user.exported", "user", &d.users["budi"].ID, nil, nil, d.ago(33, 20, 0))
	})
	d.at(d.ago(3, 18, 0), func() {
		d.log(d.asUser("demo"), "auth.logout", "user", &d.users["demo"].ID, nil, nil, d.ago(3, 18, 0))
	})

	// Rina asked support to delete her account: her trail stays, anonymised.
	deleted := d.ago(8, 14, 0)
	d.at(deleted, func() {
		rina := d.users["rina"]
		if err := services.NewUserService().Delete(rina); err != nil {
			d.check(err, "delete rina")
			return
		}
		d.log(d.asAdmin("ops"), "user.deleted", "user", &rina.ID, nil, nil, deleted)
		delete(d.users, "rina")
	})
}

// login is one member sign-in from one of the devices they had then, with
// the used magic link for the last week.
func (d *demo) login(key string, at *carbon.Carbon) {
	p := d.people[key]
	ip, ua := p.ip, p.ua
	for _, device := range d.devices[key] {
		if !device.first.Gt(at) && (device.revoked == nil || device.revoked.Gt(at)) && d.rng.Intn(3) == 0 {
			ip, ua = device.ip, device.ua
		}
	}
	d.at(at, func() {
		who := d.asUser(key)
		who.ip, who.ua = ip, ua
		d.log(who, "auth.login", "user", &d.users[key].ID, nil, nil, at)
	})
	if at.Gt(d.now.Copy().SubDays(7)) {
		d.magicLink(key, at.Copy().SubMinutes(2), true)
	}
}

func (d *demo) magicLink(key string, requested *carbon.Carbon, used bool) {
	d.at(requested, func() {
		_, hash, err := support.GenerateToken()
		d.check(err, "token")
		// The first link is asked before the account exists (auto-register, D2).
		row := models.AuthToken{Email: d.people[key].email, Purpose: services.PurposeLogin, TokenHash: hash,
			ExpiresAt: dt(requested.Copy().AddMinutes(30)), CreatedAt: dt(requested)}
		if user := d.users[key]; user != nil {
			row.UserID = &user.ID
		}
		if used {
			row.UsedAt = dt(requested.Copy().AddMinutes(2))
		}
		d.check(facades.Orm().Query().Create(&row), "magic link")
	})
}

func (d *demo) adminLogin(key string, at *carbon.Carbon) {
	requested := at.Copy().SubMinutes(2)
	if at.Gt(d.now.Copy().SubDays(7)) {
		d.at(requested, func() {
			admin := d.admins[key]
			_, hash, err := support.GenerateToken()
			d.check(err, "token")
			d.check(facades.Orm().Query().Create(&models.AdminAuthToken{AdminID: &admin.ID, Email: admin.Email, TokenHash: hash,
				ExpiresAt: dt(requested.Copy().AddMinutes(30)), UsedAt: dt(at), CreatedAt: dt(requested)}), "admin magic link")
		})
	}
	d.at(at, func() {
		d.log(d.asAdmin(key), "admin.login", "admin", &d.admins[key].ID, nil, nil, at)
	})
}
