package seeders

import (
	"fmt"
	"math/rand"
	"sort"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

type DatabaseSeeder struct {
}

// Signature The name and signature of the seeder.
func (s *DatabaseSeeder) Signature() string {
	return "DatabaseSeeder"
}

// Run seeds a demo dataset that walks every scenario of the app (PRD §3)
// over the last 90 days: teams in every role and billing state, invitations
// (pending, expired, accepted, declined, revoked), members who were removed,
// left or lost their team, KYC in every status, devices, API tokens, 2FA,
// news and banners, notifications and the activity trail.
//
// The story is planned first as dated events, then played oldest first, so
// ids grow with time like in a real database (lists sort by id). Rows are
// made through the app's services where one exists, so their side effects
// (notifications, token revocation, anonymisation) are the real ones; their
// timestamps are then moved back to the event's moment.
//
// It runs once: rebuild with `go run . artisan migrate:fresh --seed`.
func (s *DatabaseSeeder) Run() error {
	if count, _ := facades.Orm().Query().Model(&models.User{}).Where("email", "demo@saas.test").Count(); count > 0 {
		fmt.Println("Demo data is already there; rebuild it with: go run . artisan migrate:fresh --seed")
		return nil
	}

	d := newDemo()
	d.planAdmins()
	d.planCatalog()
	d.planPeople()
	d.planTeams()
	d.planSecurity()
	d.planKYC()
	d.planAPITokens()
	d.planBilling()
	d.planNews()
	d.planActivity()
	// Not one transaction: the rows go through the app's services, each
	// with its own. A failed run leaves part of the story behind.
	if err := d.play(); err != nil {
		return halfSeeded(err)
	}
	if err := d.finish(); err != nil {
		return halfSeeded(err)
	}

	// The dashboard caches banners and news; drop what the running app holds.
	_ = facades.Cache().Flush()

	return nil
}

func halfSeeded(err error) error {
	return fmt.Errorf("%w; the demo data is incomplete: rebuild it with go run . artisan migrate:fresh --seed", err)
}

// demo carries what the events share: the cast, the clock and the first error.
type demo struct {
	rng    *rand.Rand
	now    *carbon.Carbon
	err    error
	events []event

	// planned up front
	people   map[string]person
	joined   map[string]*carbon.Carbon
	lastSeen map[string]*carbon.Carbon
	teamAt   map[string]*carbon.Carbon
	devices  map[string][]deviceSpec
	articles []*articleSpec

	// filled while playing
	admins map[string]*models.Admin
	users  map[string]*models.User
	teams  map[string]*models.Team
	plans  map[string]*models.Plan
}

type event struct {
	at  *carbon.Carbon
	run func()
}

func newDemo() *demo {
	return &demo{
		rng:      rand.New(rand.NewSource(20261204)),
		now:      carbon.Now(),
		people:   map[string]person{},
		joined:   map[string]*carbon.Carbon{},
		lastSeen: map[string]*carbon.Carbon{},
		teamAt:   map[string]*carbon.Carbon{},
		devices:  map[string][]deviceSpec{},
		admins:   map[string]*models.Admin{},
		users:    map[string]*models.User{},
		teams:    map[string]*models.Team{},
		plans:    map[string]*models.Plan{},
	}
}

// at schedules fn for the moment at (events at the same moment keep their
// planning order).
func (d *demo) at(at *carbon.Carbon, fn func()) {
	d.events = append(d.events, event{at: at.Copy(), run: fn})
}

// play runs the events oldest first and stops at the first error.
func (d *demo) play() error {
	sort.SliceStable(d.events, func(i, j int) bool { return d.events[i].at.Lt(d.events[j].at) })
	for _, e := range d.events {
		e.run()
		if d.err != nil {
			return d.err
		}
	}

	return nil
}

// check keeps the first error; play stops after the event that hit it.
func (d *demo) check(err error, what string) {
	if err != nil && d.err == nil {
		d.err = fmt.Errorf("%s: %w", what, err)
	}
}

// ago is a moment days ago at hour:minute, never in the future.
func (d *demo) ago(days, hour, minute int) *carbon.Carbon {
	at := d.now.Copy().StartOfDay().SubDays(days).AddHours(hour).AddMinutes(minute)
	if !at.Lt(d.now) {
		at = d.now.Copy().SubMinutes(10 + d.rng.Intn(50))
	}

	return at
}

// in is a moment days from now (future dates: expiries, period ends).
func (d *demo) in(days int) *carbon.Carbon {
	return d.now.Copy().AddDays(days)
}

func dt(at *carbon.Carbon) *carbon.DateTime {
	if at == nil {
		return nil
	}

	return carbon.NewDateTime(at.Copy())
}

// stamp rewrites columns of one row (timestamps the services set to now).
func (d *demo) stamp(table string, id uint, values map[string]any) {
	_, err := facades.Orm().Query().Table(table).Where("id", id).Update(values)
	d.check(err, "stamp "+table)
}

// created moves a row's created_at and updated_at to at.
func (d *demo) created(table string, id uint, at *carbon.Carbon) {
	d.stamp(table, id, map[string]any{"created_at": dt(at), "updated_at": dt(at)})
}

// lastID is the newest id of a table (0 when empty).
func lastID(table string) uint {
	var row struct{ ID uint }
	_ = facades.Orm().Query().Raw("SELECT COALESCE(MAX(id), 0) AS id FROM " + table).Scan(&row)

	return row.ID
}

// during runs fn and dates the notifications it stored at at.
func (d *demo) during(at *carbon.Carbon, fn func()) {
	mark := lastID("notifications")
	fn()
	_, err := facades.Orm().Query().Table("notifications").Where("id > ?", mark).Update("created_at", dt(at))
	d.check(err, "date notifications")
}

// finish: profiles were last written at their last sign-in (the services
// touched updated_at while wiring teams), and older notifications were
// mostly read while the last days' stay unread for the bell.
func (d *demo) finish() error {
	if _, err := facades.Orm().Query().Exec("UPDATE users SET updated_at = COALESCE(last_login_at, created_at)"); err != nil {
		return err
	}

	var rows []models.Notification
	if err := facades.Orm().Query().WhereNull("read_at").Where("created_at < ?", dt(d.now.Copy().SubDays(4))).Get(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		if d.rng.Intn(100) >= 85 {
			continue
		}
		read := row.CreatedAt.Copy().AddMinutes(20 + d.rng.Intn(60*30))
		if read.Gt(d.now) {
			read = d.now.Copy().SubMinutes(30)
		}
		d.stamp("notifications", row.ID, map[string]any{"read_at": dt(read)})
	}

	return d.err
}
