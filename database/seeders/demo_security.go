package seeders

import (
	"encoding/json"
	"fmt"
	"image/color"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

// DemoTOTPSecret is the authenticator secret of hana@saas.test and
// ops@saas.test (add it to an authenticator app by hand); DemoRecoveryCodes
// are their recovery codes. 2FA itself is off until an admin switches
// security.two_factor_enabled on.
const DemoTOTPSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

var DemoRecoveryCodes = []string{
	"c0ffee0000000001", "c0ffee0000000002", "c0ffee0000000003", "c0ffee0000000004",
	"c0ffee0000000005", "c0ffee0000000006", "c0ffee0000000007", "c0ffee0000000008",
}

// deviceSpec is a planned sign-in device.
type deviceSpec struct {
	ua, ip      string
	first, last *carbon.Carbon
	revoked     *carbon.Carbon
	alert       bool // an extra device: the new-device alert went out
}

// planSecurity: devices (with new-device alerts, sign-outs, an admin
// sign-out of a suspended member), 2FA on and off, email changes and
// suspensions.
func (d *demo) planSecurity() {
	for _, p := range cast {
		specs := []deviceSpec{{ua: p.ua, ip: p.ip, first: d.joined[p.key], last: d.lastSeen[p.key]}}
		switch {
		case p.key == "demo":
			specs = append(specs,
				deviceSpec{ua: uaSafariIPhone, ip: "203.0.113.11", first: d.ago(60, 19, 30), last: d.ago(41, 21, 0), revoked: d.ago(40, 9, 5), alert: true},
				deviceSpec{ua: uaFirefoxLinux, ip: "198.51.100.200", first: d.ago(20, 23, 40), last: d.ago(20, 23, 55), alert: true})
		case p.joined > 12 && d.rng.Intn(2) == 0:
			phone, ip := uaChromeAndroid, fmt.Sprintf("192.0.2.%d", 150+d.rng.Intn(90))
			if d.rng.Intn(2) == 0 {
				phone = uaSafariIPhone
			}
			if phone != p.ua {
				first := d.joinedAt(p.key).AddDays(2 + d.rng.Intn(p.joined/2))
				last := first.Copy().AddDays(d.rng.Intn(p.joined/3 + 1))
				if last.Gt(d.lastSeen[p.key]) {
					last = d.lastSeen[p.key].Copy()
				}
				if first.Lt(d.lastSeen[p.key]) {
					specs = append(specs, deviceSpec{ua: phone, ip: ip, first: first, last: last, alert: true})
				}
			}
		}
		if p.key == "yusuf" {
			for i := range specs {
				specs[i].revoked = d.ago(20, 14, 1)
			}
		}
		d.devices[p.key] = specs
		for _, spec := range specs {
			d.at(spec.first, func() { d.device(p.key, spec) })
		}
	}

	// Yusuf was suspended; an admin signed him out everywhere.
	suspended := d.ago(20, 14, 0)
	d.at(suspended, func() {
		yusuf := d.users["yusuf"]
		d.stamp("users", yusuf.ID, map[string]any{"suspended_at": dt(suspended)})
		yusuf.SuspendedAt = dt(suspended)
		d.log(d.asAdmin("root"), "admin.user_suspended", "user", &yusuf.ID, nil, nil, suspended)
		d.log(d.asAdmin("root"), "device.revoked_by_admin", "user", &yusuf.ID, nil, map[string]any{"count": len(d.devices["yusuf"])}, suspended.Copy().AddMinutes(1))
	})
	// Lina was suspended by mistake and let back in.
	d.at(d.ago(40, 10, 0), func() {
		d.log(d.asAdmin("ops"), "admin.user_suspended", "user", &d.users["lina"].ID, nil, nil, d.ago(40, 10, 0))
	})
	d.at(d.ago(38, 9, 30), func() {
		d.log(d.asAdmin("ops"), "admin.user_unsuspended", "user", &d.users["lina"].ID, nil, nil, d.ago(38, 9, 30))
	})

	// Two addresses fixed by an admin, not confirmed by their owners yet (I6).
	for _, row := range []struct {
		key  string
		days int
	}{{"cahyo", 63}, {"irfan", 20}} {
		at := d.ago(row.days, 11, 0)
		d.at(at, func() {
			d.log(d.asAdmin("ops"), "admin.user_edited", "user", &d.users[row.key].ID, nil, map[string]any{"email_changed": true}, at)
		})
	}

	// 2FA: Hana and the ops admin use it; Ivan tried it and turned it off.
	d.at(d.ago(80, 9, 0), func() {
		d.twoFactor("admins", d.admins["ops"].ID, d.ago(80, 9, 0))
		d.log(d.asAdmin("ops"), "2fa.enabled", "admin", &d.admins["ops"].ID, nil, nil, d.ago(80, 9, 0))
	})
	d.at(d.ago(60, 20, 10), func() {
		d.twoFactor("users", d.users["hana"].ID, d.ago(60, 20, 10))
		d.log(d.asUser("hana"), "2fa.enabled", "user", &d.users["hana"].ID, nil, nil, d.ago(60, 20, 10))
	})
	d.at(d.ago(40, 21, 0), func() {
		d.log(d.asUser("ivan"), "2fa.enabled", "user", &d.users["ivan"].ID, nil, nil, d.ago(40, 21, 0))
	})
	d.at(d.ago(39, 8, 15), func() {
		ivan := d.users["ivan"]
		d.log(d.asUser("ivan"), "2fa.disabled", "user", &ivan.ID, nil, nil, d.ago(39, 8, 15))
		d.notify(ivan, "security.2fa_disabled", nil, map[string]any{"url": "/settings/two-factor"}, d.ago(39, 8, 15))
	})

	// Email change: Joko's went through; Citra's link is waiting in her mailbox.
	changed := d.ago(30, 13, 0)
	d.at(changed, func() {
		joko := d.users["joko"]
		_, hash, err := support.GenerateToken()
		d.check(err, "token")
		d.check(facades.Orm().Query().Create(&models.AuthToken{UserID: &joko.ID, Email: joko.Email, Purpose: services.PurposeEmailChange, TokenHash: hash,
			ExpiresAt: dt(changed.Copy().AddMinutes(30)), UsedAt: dt(changed.Copy().AddMinutes(4)), CreatedAt: dt(changed)}), "email change token")
		d.log(d.asUser("joko"), "user.email_change_requested", "user", &joko.ID, nil, nil, changed)
		d.notify(joko, "security.email_changed", map[string]string{"email": joko.Email}, map[string]any{"url": "/settings/profile"}, changed.Copy().AddMinutes(4))
	})
	requested := d.now.Copy().SubMinutes(8)
	d.at(requested, func() {
		citra := d.users["citra"]
		_, err := services.NewAuthService().RequestEmailChange(citra, "citra.lestari@saas.test")
		d.check(err, "email change request")
		_, err = facades.Orm().Query().Table("auth_tokens").Where("user_id", citra.ID).Where("purpose", services.PurposeEmailChange).
			Update(map[string]any{"created_at": dt(requested), "expires_at": dt(requested.Copy().AddMinutes(30))})
		d.check(err, "date email change request")
		d.log(d.asUser("citra"), "user.email_change_requested", "user", &citra.ID, nil, nil, requested)
	})
}

// device stores a sign-in device; an extra device of an account raises the
// new-device alert (email link + in-app notification, D21).
func (d *demo) device(key string, spec deviceSpec) {
	user := d.users[key]
	browser, os := support.ParseUserAgent(spec.ua)
	row := models.UserDevice{UserID: user.ID, Browser: browser, OS: os, Fingerprint: browser + "|" + os, UserAgent: spec.ua, IP: spec.ip,
		LastSeenAt: dt(spec.last), RevokedAt: dt(spec.revoked), CreatedAt: dt(spec.first), UpdatedAt: dt(spec.last)}
	if spec.alert {
		_, hash, err := support.GenerateToken()
		d.check(err, "device token")
		row.RevokeTokenHash = &hash
	}
	if err := facades.Orm().Query().Create(&row); err != nil {
		d.check(err, "device")
		return
	}
	d.stamp("user_devices", row.ID, map[string]any{"created_at": dt(spec.first), "updated_at": dt(spec.last)})
	if spec.alert {
		d.notify(user, "security.new_device", map[string]string{"device": services.DeviceName(&row), "ip": spec.ip}, map[string]any{"url": "/settings/devices"}, spec.first)
	}
}

// twoFactor arms TOTP with the demo secret and recovery codes (I16).
func (d *demo) twoFactor(table string, id uint, at *carbon.Carbon) {
	secret, err := facades.Crypt().EncryptString(DemoTOTPSecret)
	d.check(err, "encrypt totp")
	hashes := make([]string, 0, len(DemoRecoveryCodes))
	for _, code := range DemoRecoveryCodes {
		hashes = append(hashes, support.HashToken(code))
	}
	codes, _ := json.Marshal(hashes)
	d.stamp(table, id, map[string]any{"totp_secret": secret, "totp_confirmed_at": dt(at), "recovery_codes": models.JSON(codes)})
}

// notify stores a catalog notification in the user's locale, dated at
// (call it from an event at that moment).
func (d *demo) notify(user *models.User, kind string, replaces map[string]string, data map[string]any, at *carbon.Carbon) {
	d.during(at, func() {
		d.check(services.NewNotificationService().NotifyText(user, kind, replaces, data), "notify "+kind)
	})
}

// planKYC: every status, a rejection followed by an approved resubmission,
// reviews by both admins (D20). Files are stored encrypted like real uploads.
func (d *demo) planKYC() {
	for _, row := range []struct {
		user, admin string
		submitted   int
		reviewed    int    // days ago; -1 = pending
		reason      string // rejection reason
		tint        color.RGBA
	}{
		{"demo", "ops", 72, 71, "", color.RGBA{R: 59, G: 130, B: 246, A: 255}},
		{"hana", "ops", 62, 61, "Selfie tidak memperlihatkan dokumen yang sama. Mohon foto ulang sambil memegang KTP.", color.RGBA{R: 236, G: 72, B: 153, A: 255}},
		{"hana", "root", 60, 59, "", color.RGBA{R: 236, G: 72, B: 153, A: 255}},
		{"tono", "ops", 40, 39, "", color.RGBA{R: 16, G: 185, B: 129, A: 255}},
		{"yusuf", "ops", 36, 35, "Nama di dokumen tidak sama dengan nama akun.", color.RGBA{R: 245, G: 158, B: 11, A: 255}},
		{"citra", "ops", 21, 20, "Foto KTP buram, mohon foto ulang di tempat yang terang.", color.RGBA{R: 20, G: 184, B: 166, A: 255}},
		{"rina", "root", 20, 19, "", color.RGBA{R: 139, G: 92, B: 246, A: 255}},
		{"nina", "root", 16, 15, "", color.RGBA{R: 239, G: 68, B: 68, A: 255}},
		{"rudi", "", 5, -1, "", color.RGBA{R: 99, G: 102, B: 241, A: 255}},
		{"budi", "", 2, -1, "", color.RGBA{R: 34, G: 197, B: 94, A: 255}},
		{"ivan", "", 1, -1, "", color.RGBA{R: 234, G: 88, B: 12, A: 255}},
	} {
		submitted := d.ago(row.submitted, 19, 20)
		var submission *models.KycSubmission
		d.at(submitted, func() {
			var err error
			submission, err = services.NewKYCService().Submit(d.users[row.user], services.KYCInput{Document: cardPNG(row.tint, false), Selfie: cardPNG(row.tint, true)})
			if err != nil {
				d.check(err, "kyc "+row.user)
				return
			}
			d.created("kyc_submissions", submission.ID, submitted)
			d.log(d.asUser(row.user), "kyc.submitted", "kyc", &submission.ID, nil, nil, submitted)
		})
		if row.reviewed < 0 {
			continue
		}
		reviewed := d.ago(row.reviewed, 10, 30)
		d.at(reviewed, func() {
			kyc, admin := services.NewKYCService(), d.admins[row.admin]
			d.during(reviewed, func() {
				if row.reason == "" {
					d.check(kyc.Approve(admin, submission), "approve kyc")
				} else {
					d.check(kyc.Reject(admin, submission, row.reason), "reject kyc")
				}
			})
			d.stamp("kyc_submissions", submission.ID, map[string]any{"reviewed_at": dt(reviewed), "updated_at": dt(reviewed)})
		})
	}
}

// planAPITokens: live, recently used, never used, expiring, expired and
// revoked tokens by owners and admins (I15); Eko's goes when he is removed.
func (d *demo) planAPITokens() {
	var old *models.ApiToken
	d.token("acme", "demo", "Old report script", d.ago(80, 9, 0), nil, d.ago(41, 23, 0), &old)
	d.token("acme", "eko", "Eko's laptop script", d.ago(70, 14, 5), nil, d.ago(47, 9, 0), nil)
	d.token("acme", "demo", "CI deploy", d.ago(60, 10, 0), nil, d.now.Copy().SubMinutes(65), nil)
	d.token("acme", "demo", "Temporary audit", d.ago(50, 14, 0), d.ago(10, 0, 0), d.ago(12, 16, 0), nil)
	d.token("globex", "hana", "Data warehouse", d.ago(50, 11, 0), nil, d.now.Copy().SubMinutes(190), nil)
	d.revokeToken("acme", "demo", &old, d.ago(40, 9, 10))
	d.token("acme", "budi", "Zapier sync", d.ago(30, 15, 0), d.in(60), d.ago(1, 7, 30), nil)
	d.token("wayne", "umar", "Reporting", d.ago(30, 10, 0), nil, d.ago(7, 6, 0), nil)
	d.token("arunika", "hesti", "Website form", d.ago(25, 12, 0), nil, d.ago(2, 18, 0), nil)
	d.token("globex", "ivan", "Monitoring", d.ago(20, 16, 0), d.in(160), d.now.Copy().SubMinutes(12), nil)
	d.token("initech", "nina", "Trial integration", d.ago(9, 13, 0), d.in(21), nil, nil)
}

// token creates an API token through the service, then dates it. An expiry
// in the past makes an expired token.
func (d *demo) token(teamKey, userKey, name string, created, expires, lastUsed *carbon.Carbon, out **models.ApiToken) {
	d.at(created, func() {
		team, user := d.teams[teamKey], d.users[userKey]
		var expiry *carbon.DateTime
		if expires != nil {
			expiry = dt(d.in(30))
		}
		var row *models.ApiToken
		var err error
		d.during(created, func() {
			_, row, err = services.NewApiTokenService().Create(user, team, name, expiry)
		})
		if err != nil {
			d.check(err, "api token "+name)
			return
		}
		row.CreatedAt, row.LastUsedAt = dt(created), dt(lastUsed)
		if expires != nil {
			row.ExpiresAt = dt(expires)
		}
		d.stamp("api_tokens", row.ID, map[string]any{"created_at": row.CreatedAt, "last_used_at": row.LastUsedAt, "expires_at": row.ExpiresAt})
		d.log(d.asUser(userKey), "api_token.created", "api_token", &row.ID, &team.ID, map[string]any{"name": name}, created)
		if out != nil {
			*out = row
		}
	})
}

func (d *demo) revokeToken(teamKey, actorKey string, token **models.ApiToken, at *carbon.Carbon) {
	d.at(at, func() {
		team, row := d.teams[teamKey], *token
		d.check(services.NewApiTokenService().Revoke(d.users[actorKey], team, row), "revoke token")
		d.stamp("api_tokens", row.ID, map[string]any{"revoked_at": dt(at)})
		d.log(d.asUser(actorKey), "api_token.revoked", "api_token", &row.ID, &team.ID, map[string]any{"name": row.Name}, at)
	})
}
