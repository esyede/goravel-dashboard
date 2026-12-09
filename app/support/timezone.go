package support

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	// The zone database is compiled in: the single binary shows dates in
	// any zone on any host (distroless, Windows, minimal images).
	_ "time/tzdata"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// The database and every computation keep UTC (app.timezone); only what a
// person reads is shown in a display timezone: the member's own (profile),
// else the app's (Settings › System); while app.lock_timezone is on, the
// app's for everyone. That covers dates on pages, mails and
// exports, and the days the date filters and daily charts are cut on. Never
// bind a display-zone time to a query or store it: carbon writes a time in
// its own zone, and SQLite compares the text.

// DisplayTimezoneSetting reads the app's zone name; services points it at
// the admin setting.
var DisplayTimezoneSetting = func() string { return carbon.UTC }

// TimezoneLockedSetting reads app.lock_timezone; services points it at the
// admin setting.
var TimezoneLockedSetting = func() bool { return false }

type displayZoneCache struct {
	loc    *time.Location
	locked bool
	until  time.Time
}

var displayZone atomic.Pointer[displayZoneCache]

// displayZoneTTL bounds how long a process keeps the zone it read: dates
// are formatted many times per page, the setting is read once in a while.
const displayZoneTTL = 5 * time.Second

// AppZone is the app's display timezone (UTC when the setting is unusable):
// admin pages, and members who have not picked their own.
func AppZone() *time.Location {
	return displaySettings().loc
}

// TimezoneLocked reports whether every member reads times in the app's zone
// (app.lock_timezone), whatever they picked.
func TimezoneLocked() bool {
	return displaySettings().locked
}

func displaySettings() *displayZoneCache {
	cached := displayZone.Load()
	if cached != nil && time.Now().Before(cached.until) {
		return cached
	}

	loc, ok := LoadZone(DisplayTimezoneSetting())
	if !ok {
		loc = time.UTC
	}
	cached = &displayZoneCache{loc: loc, locked: TimezoneLockedSetting(), until: time.Now().Add(displayZoneTTL)}
	displayZone.Store(cached)

	return cached
}

// ForgetDisplayZone makes the next date read the settings again (after
// they were saved).
func ForgetDisplayZone() {
	displayZone.Store(nil)
}

// LoadZone loads one of Timezones; anything else is refused.
func LoadZone(name string) (*time.Location, bool) {
	if !slices.Contains(Timezones, name) {
		return nil, false
	}
	loc, err := time.LoadLocation(name)

	return loc, err == nil
}

// MemberZone is the zone a member reads times in, given the zone they
// picked: the app's while it is locked, else theirs, else the app's (for ""
// or a name that is no longer valid).
func MemberZone(name string) *time.Location {
	if name != "" && !TimezoneLocked() {
		if loc, ok := LoadZone(name); ok {
			return loc
		}
	}

	return AppZone()
}

const zoneContextKey = "display.zone"

// Zone is the zone a request reads times in: the signed-in member's own,
// else the app's (admin pages, guests). A nil ctx is the app's.
func Zone(ctx http.Context) *time.Location {
	if ctx == nil {
		return AppZone()
	}
	if loc, ok := ctx.Value(zoneContextKey).(*time.Location); ok {
		return loc
	}
	loc := UserZone(User(ctx))
	ctx.WithValue(zoneContextKey, loc)

	return loc
}

// ForgetZone drops the request's cached zone (the member just changed it).
func ForgetZone(ctx http.Context) {
	ctx.WithValue(zoneContextKey, nil)
}

// FormatTime renders a stored time in loc with a carbon layout ("" for nil).
func FormatTime(loc *time.Location, at *carbon.DateTime, layout string) string {
	if at == nil {
		return ""
	}

	return at.Copy().SetLocation(loc).Format(layout)
}

// InZone is c (or now, when nil) in loc, for output and for finding day
// boundaries.
func InZone(loc *time.Location, c *carbon.Carbon) *carbon.Carbon {
	if c == nil {
		c = carbon.Now()
	}

	return c.Copy().SetLocation(loc)
}

// Today is today's date (YYYY-MM-DD) in loc.
func Today(loc *time.Location) string {
	return InZone(loc, nil).ToDateString()
}

// StoredTime turns a display-zone time back into the UTC value to store or
// bind to a query.
func StoredTime(c *carbon.Carbon) *carbon.DateTime {
	if c == nil {
		return nil
	}

	return carbon.NewDateTime(c.Copy().SetLocation(time.UTC))
}

// ParseInZone reads a date or time a person typed (they mean loc) with a Go
// layout; the result is in UTC. nil when invalid.
func ParseInZone(loc *time.Location, value, layout string) *carbon.Carbon {
	parsed := carbon.ParseByLayout(value, layout, loc.String())
	if parsed.HasError() || parsed.IsZero() {
		return nil
	}

	return parsed.SetLocation(time.UTC)
}

// ExportTime is a stored time for a data export: ISO 8601 in loc with its
// offset (unambiguous wherever the file is read); nil stays null.
func ExportTime(loc *time.Location, at *carbon.DateTime) any {
	if at == nil || at.IsZero() {
		return nil
	}

	return at.StdTime().In(loc).Format(time.RFC3339)
}

// ZoneOffset is the zone's current UTC offset, "UTC+07:00".
func ZoneOffset(loc *time.Location) string {
	_, seconds := time.Now().In(loc).Zone()
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}

	return "UTC" + sign + time.Unix(int64(seconds), 0).UTC().Format("15:04")
}

// TimezoneChoice is one entry of the timezone picker.
type TimezoneChoice struct {
	Name   string
	Offset string // current offset, "UTC+07:00"
}

// zoneLocations loads Timezones once; offsets are taken at each call (DST).
var zoneLocations = sync.OnceValue(func() []*time.Location {
	locations := make([]*time.Location, 0, len(Timezones))
	for _, name := range Timezones {
		if loc, err := time.LoadLocation(name); err == nil {
			locations = append(locations, loc)
		}
	}

	return locations
})

// TimezoneChoices lists every selectable zone with its current offset.
func TimezoneChoices() []TimezoneChoice {
	locations := zoneLocations()
	choices := make([]TimezoneChoice, len(locations))
	for i, loc := range locations {
		choices[i] = TimezoneChoice{Name: loc.String(), Offset: ZoneOffset(loc)}
	}

	return choices
}

// Stamp is a stored time as a page shows it: Text in the display timezone,
// ISO the instant for <time datetime>, UTC the tooltip that ties it to logs
// and the database (admin pages only, see AdminStamp; "" elsewhere and while
// the display timezone is UTC itself).
type Stamp struct {
	Text string `json:"text"`
	ISO  string `json:"iso"`
	UTC  string `json:"utc"`
}

// StampTime is FormatTime for a member page: the text plus the instant
// <time> carries. The zero Stamp (empty Text) stands for a missing time.
func StampTime(loc *time.Location, at *carbon.DateTime, layout string) Stamp {
	if at == nil || at.IsZero() {
		return Stamp{}
	}

	return Stamp{Text: FormatTime(loc, at, layout), ISO: at.StdTime().UTC().Format(time.RFC3339)}
}

// AdminStamp is StampTime for the admin panel: in the app's timezone, with
// the UTC time as a tooltip (admins match times against logs, the database
// and payment gateways, all in UTC).
func AdminStamp(at *carbon.DateTime, layout string) Stamp {
	loc := AppZone()
	stamp := StampTime(loc, at, layout)
	if stamp.Text != "" && loc.String() != "UTC" {
		stamp.UTC = at.StdTime().UTC().Format("2006-01-02 15:04") + " UTC"
	}

	return stamp
}

// UserZone is a member's display timezone (the app's for nil).
func UserZone(user *models.User) *time.Location {
	if user == nil {
		return AppZone()
	}

	return MemberZone(user.Timezone)
}
