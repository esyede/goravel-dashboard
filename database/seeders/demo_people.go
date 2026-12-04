package seeders

import (
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// person is one member of the cast. joined and last are days ago (sign-up,
// last sign-in).
type person struct {
	key, name, email, locale string
	joined, last             int
	ua, ip                   string // the browser they signed up with
	pending                  bool   // signed in once, onboarding not finished (D2)
	unverified               bool   // an admin changed the address; not confirmed yet (I6)
}

// User agents of the demo devices (browser + OS read by support.ParseUserAgent).
const (
	uaChromeMac     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	uaSafariMac     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15"
	uaSafariIPhone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
	uaChromeWindows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	uaEdgeWindows   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0"
	uaFirefoxLinux  = "Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"
	uaChromeAndroid = "Mozilla/5.0 (Linux; Android 14; SM-A546E) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	uaSamsung       = "Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36"
	uaAdmin         = uaChromeMac
	ipAdmin         = "198.51.100.10"
)

// cast lists everyone; the team stories in demo_teams.go give them their
// place. IPs come from the documentation ranges (RFC 5737).
var cast = []person{
	// Acme Inc — Pro monthly, renewal invoice open.
	{"demo", "Demo", "demo@saas.test", "en", 88, 0, uaChromeMac, "203.0.113.10", false, false},
	{"budi", "Budi Santoso", "budi@saas.test", "id", 85, 1, uaChromeWindows, "203.0.113.21", false, false},
	{"citra", "Citra Lestari", "citra@saas.test", "id", 84, 2, uaSafariIPhone, "203.0.113.22", false, false},
	{"dimas", "Dimas Pratama", "dimas@saas.test", "id", 80, 6, uaChromeAndroid, "203.0.113.23", false, false},
	{"eko", "Eko Wahyudi", "eko@saas.test", "id", 78, 46, uaEdgeWindows, "203.0.113.24", false, false},
	// Globex Corp — Business yearly with a scheduled downgrade; seats full.
	{"hana", "Hana Kusuma", "hana@saas.test", "id", 75, 0, uaSafariMac, "198.51.100.31", false, false},
	{"ivan", "Ivan Gunawan", "ivan@saas.test", "en", 74, 3, uaFirefoxLinux, "198.51.100.32", false, false},
	{"joko", "Joko Susilo", "joko@saas.test", "id", 70, 10, uaChromeWindows, "198.51.100.33", false, false},
	{"kiki", "Kiki Amelia", "kiki@saas.test", "id", 69, 5, uaSamsung, "198.51.100.34", false, false},
	{"lina", "Lina Marlina", "lina@saas.test", "en", 60, 20, uaChromeMac, "198.51.100.35", false, false},
	{"mira", "Mira Anggraini", "mira@saas.test", "id", 58, 8, uaSafariIPhone, "198.51.100.36", false, false},
	// Initech — trial ending soon.
	{"nina", "Nina Hartono", "nina@saas.test", "en", 20, 1, uaChromeMac, "192.0.2.41", false, false},
	{"oscar", "Oscar Siregar", "oscar@saas.test", "en", 18, 4, uaChromeWindows, "192.0.2.42", false, false},
	{"fajar", "Fajar Nugroho", "fajar@saas.test", "id", 17, 12, uaChromeAndroid, "192.0.2.43", false, false},
	{"putri", "Putri Ayu", "putri@saas.test", "id", 10, 2, uaSafariIPhone, "192.0.2.44", false, false},
	// Umbrella Labs — renewal late, in grace.
	{"rudi", "Rudi Hermawan", "rudi@saas.test", "id", 65, 1, uaEdgeWindows, "192.0.2.51", false, false},
	{"yusuf", "Yusuf Maulana", "yusuf@saas.test", "id", 50, 21, uaChromeAndroid, "192.0.2.52", false, false},
	{"zaki", "Zaki Firmansyah", "zaki@saas.test", "id", 48, 9, uaChromeWindows, "192.0.2.53", false, false},
	// Stark Studio — legacy plan ended.
	{"sinta", "Sinta Dewi", "sinta@saas.test", "en", 55, 15, uaSafariMac, "192.0.2.61", false, false},
	{"teguh", "Teguh Prasetyo", "teguh@saas.test", "id", 54, 33, uaChromeWindows, "192.0.2.62", false, false},
	// Wayne Enterprises — renewal stopped (cancel at period end).
	{"tono", "Tono Wijaya", "tono@saas.test", "id", 45, 3, uaChromeMac, "203.0.113.71", false, false},
	{"umar", "Umar Hakim", "umar@saas.test", "id", 44, 7, uaFirefoxLinux, "203.0.113.72", false, false},
	{"vera", "Vera Natalia", "vera@saas.test", "en", 43, 11, uaSafariIPhone, "203.0.113.73", false, false},
	// Gilang: deleted his first team, then started Gilang Studio.
	{"gilang", "Gilang Ramadhan", "gilang@saas.test", "id", 40, 2, uaChromeAndroid, "198.51.100.81", false, false},
	{"wulan", "Wulan Sari", "wulan@saas.test", "id", 38, 25, uaChromeWindows, "198.51.100.82", false, false},
	{"xena", "Xenia Putri", "xenia@saas.test", "id", 28, 6, uaSamsung, "198.51.100.83", false, false},
	// Free teams without billing history.
	{"agus", "Agus Salim", "agus@saas.test", "id", 72, 14, uaChromeWindows, "203.0.113.101", false, false},
	{"bella", "Bella Safitri", "bella@saas.test", "id", 71, 19, uaSafariIPhone, "203.0.113.102", false, false},
	{"cahyo", "Cahyo Kurniawan", "cahyo@saas.test", "id", 66, 64, uaEdgeWindows, "203.0.113.103", false, true},
	{"dewi", "Dewi Lestari", "dewi@saas.test", "id", 62, 4, uaChromeMac, "203.0.113.104", false, false},
	{"edo", "Edo Saputra", "edo@saas.test", "id", 61, 52, uaChromeAndroid, "203.0.113.105", false, false},
	{"fitri", "Fitri Handayani", "fitri@saas.test", "id", 35, 1, uaSafariIPhone, "203.0.113.106", false, false},
	{"galih", "Galih Permana", "galih@saas.test", "id", 33, 13, uaFirefoxLinux, "203.0.113.107", false, false},
	{"hesti", "Hesti Wulandari", "hesti@saas.test", "en", 30, 2, uaChromeMac, "203.0.113.108", false, false},
	{"irfan", "Irfan Hakim", "irfan@saas.test", "id", 26, 26, uaChromeWindows, "203.0.113.109", false, true},
	{"jessica", "Jessica Tanoto", "jessica@saas.test", "en", 22, 0, uaSafariMac, "203.0.113.110", false, false},
	{"kevin", "Kevin Sanjaya", "kevin@saas.test", "id", 14, 3, uaChromeAndroid, "203.0.113.111", false, false},
	{"rina", "Rina Melati", "rina@saas.test", "id", 32, 9, uaChromeWindows, "203.0.113.112", false, false},
	// No team: inactive since long ago, and two recent sign-ups.
	{"lukman", "Lukman Hakim", "lukman@saas.test", "id", 86, 83, uaChromeWindows, "192.0.2.121", false, false},
	{"maya", "Maya Puspita", "maya@saas.test", "en", 7, 7, uaSafariIPhone, "192.0.2.122", false, false},
	{"fresh", "", "fresh@saas.test", "en", 0, 0, uaChromeMac, "192.0.2.123", true, false},
}

// planPeople dates every sign-up and last sign-in, and creates each account
// at its sign-up as it stands after onboarding (D2); team membership comes
// from the stories.
func (d *demo) planPeople() {
	for _, p := range cast {
		joined := d.ago(p.joined, 8+d.rng.Intn(10), d.rng.Intn(60))
		last := d.ago(p.last, 7+d.rng.Intn(12), d.rng.Intn(60))
		if p.last == 0 {
			last = d.now.Copy().SubMinutes(20 + d.rng.Intn(120))
		}
		if last.Lt(joined) {
			last = joined.Copy().AddMinutes(2)
		}
		d.people[p.key], d.joined[p.key], d.lastSeen[p.key] = p, joined, last

		d.at(joined, func() {
			user := models.User{Name: p.name, Email: p.email, Locale: p.locale, LastLoginAt: dt(last)}
			if !p.unverified {
				user.EmailVerifiedAt = dt(joined)
			}
			if !p.pending {
				user.TermsAcceptedAt = dt(joined.Copy().AddMinutes(3))
			}
			if err := facades.Orm().Query().Create(&user); err != nil {
				d.check(err, "user "+p.email)
				return
			}
			d.created("users", user.ID, joined)
			user.CreatedAt = dt(joined)
			d.users[p.key] = &user
		})
	}
}

// joinedAt is when a person signed up.
func (d *demo) joinedAt(key string) *carbon.Carbon {
	return d.joined[key].Copy()
}
