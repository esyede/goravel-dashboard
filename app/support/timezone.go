package support

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	// The zone database is compiled in: the single binary shows dates in
	// any zone on any host (distroless, Windows, minimal images).
	_ "time/tzdata"

	"github.com/goravel/framework/support/carbon"
)

// The database and every computation keep UTC (app.timezone); only what a
// person reads is shown in the display timezone (Settings › System): dates
// on pages, mails and exports, and the days the date filters and daily
// charts are cut on. Never bind a display-zone time to a query or store it:
// carbon writes a time in its own zone, and SQLite compares the text.

// DisplayTimezoneSetting reads the configured zone name; services points it
// at the admin setting.
var DisplayTimezoneSetting = func() string { return carbon.UTC }

type displayZoneCache struct {
	loc   *time.Location
	until time.Time
}

var displayZone atomic.Pointer[displayZoneCache]

// displayZoneTTL bounds how long a process keeps the zone it read: dates
// are formatted many times per page, the setting is read once in a while.
const displayZoneTTL = 5 * time.Second

// DisplayZone is the display timezone (UTC when the setting is unusable).
func DisplayZone() *time.Location {
	cached := displayZone.Load()
	if cached != nil && time.Now().Before(cached.until) {
		return cached.loc
	}

	loc, ok := LoadZone(DisplayTimezoneSetting())
	if !ok {
		loc = time.UTC
	}
	displayZone.Store(&displayZoneCache{loc: loc, until: time.Now().Add(displayZoneTTL)})

	return loc
}

// DisplayZoneName is the display timezone's IANA name.
func DisplayZoneName() string {
	return DisplayZone().String()
}

// ForgetDisplayZone makes the next date read the setting again (after it
// was saved).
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

// InDisplayZone is c (or now, when nil) in the display timezone, for
// output and for finding day boundaries.
func InDisplayZone(c *carbon.Carbon) *carbon.Carbon {
	if c == nil {
		c = carbon.Now()
	}

	return c.Copy().SetLocation(DisplayZone())
}

// DisplayToday is today's date (YYYY-MM-DD) in the display timezone.
func DisplayToday() string {
	return InDisplayZone(nil).ToDateString()
}

// StoredTime turns a display-zone time back into the UTC value to store or
// bind to a query.
func StoredTime(c *carbon.Carbon) *carbon.DateTime {
	if c == nil {
		return nil
	}

	return carbon.NewDateTime(c.Copy().SetLocation(time.UTC))
}

// ParseInDisplayZone reads a date or time typed by a person (they mean the
// display timezone) with layout; the result is in UTC. nil when invalid.
func ParseInDisplayZone(value, layout string) *carbon.Carbon {
	parsed := carbon.ParseByLayout(value, layout, DisplayZoneName())
	if parsed.HasError() || parsed.IsZero() {
		return nil
	}

	return parsed.SetLocation(time.UTC)
}

// ExportTime is a stored time for a data export: ISO 8601 in the display
// timezone with its offset (unambiguous wherever the file is read); nil
// stays null.
func ExportTime(at *carbon.DateTime) any {
	if at == nil || at.IsZero() {
		return nil
	}

	return at.Copy().SetLocation(DisplayZone()).StdTime().Format(time.RFC3339)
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
