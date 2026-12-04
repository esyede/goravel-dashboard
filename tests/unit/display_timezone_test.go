package unit

import (
	"testing"
	"time"

	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goravel/app/models"
	"goravel/app/support"
)

// withDisplayZone runs fn with the display timezone set to zone.
func withDisplayZone(t *testing.T, zone string, fn func()) {
	previous := support.DisplayTimezoneSetting
	support.DisplayTimezoneSetting = func() string { return zone }
	support.ForgetDisplayZone()
	t.Cleanup(func() {
		support.DisplayTimezoneSetting = previous
		support.ForgetDisplayZone()
	})
	fn()
}

func boundTime(t *testing.T, arg any) time.Time {
	t.Helper()
	value, ok := arg.(*carbon.DateTime)
	require.True(t, ok)
	_, offset := value.StdTime().Zone()
	assert.Zero(t, offset, "bound times are UTC")

	return value.StdTime()
}

func TestDisplayZoneRefusesUnknownZones(t *testing.T) {
	for _, zone := range []string{"Mars/Base", "Local", "Asia/Calcutta", "", "../../etc/passwd"} {
		withDisplayZone(t, zone, func() {
			assert.Equal(t, "UTC", support.AppZone().String(), zone)
		})
	}
	withDisplayZone(t, "Asia/Jakarta", func() {
		assert.Equal(t, "Asia/Jakarta", support.AppZone().String())
	})
}

// A date filter picks whole days of the display timezone; the query gets
// their UTC bounds.
func TestDayRangeCutsDisplayZoneDays(t *testing.T) {
	withDisplayZone(t, "Asia/Jakarta", func() {
		clauses, args := support.DayRange{From: "2026-12-05", To: "2026-12-05"}.Clauses("created_at")
		assert.Equal(t, []string{"created_at >= ?", "created_at < ?"}, clauses)
		require.Len(t, args, 2)
		assert.Equal(t, time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC), boundTime(t, args[0]))
		assert.Equal(t, time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC), boundTime(t, args[1]))
	})

	// A DST day is 23 hours long: 2026-03-08 in New York.
	withDisplayZone(t, "America/New_York", func() {
		_, args := support.DayRange{From: "2026-03-08", To: "2026-03-08"}.Clauses("created_at")
		require.Len(t, args, 2)
		assert.Equal(t, 23*time.Hour, boundTime(t, args[1]).Sub(boundTime(t, args[0])))
	})
}

func TestTypedTimesAreReadInTheDisplayZone(t *testing.T) {
	withDisplayZone(t, "Asia/Jakarta", func() {
		zone := support.AppZone()
		parsed := support.ParseInZone(zone, "2026-12-05T03:30", "2006-01-02T15:04")
		require.NotNil(t, parsed)
		stored := support.StoredTime(parsed)
		assert.Equal(t, time.Date(2026, 12, 4, 20, 30, 0, 0, time.UTC), stored.StdTime())
		assert.Equal(t, "2026-12-05 03:30", support.FormatTime(zone, stored, "Y-m-d H:i"))
		assert.Equal(t, "2026-12-05T03:30:00+07:00", support.ExportTime(zone, stored))
		assert.Nil(t, support.ParseInZone(zone, "not a time", "2006-01-02T15:04"))
		assert.Nil(t, support.ExportTime(zone, nil))

		// Member pages: the time alone; the admin panel adds UTC as a tooltip.
		assert.Equal(t, support.Stamp{Text: "2026-12-05 03:30", ISO: "2026-12-04T20:30:00Z"}, support.StampTime(zone, stored, "Y-m-d H:i"))
		assert.Equal(t, support.Stamp{Text: "2026-12-05 03:30", ISO: "2026-12-04T20:30:00Z", UTC: "2026-12-04 20:30 UTC"}, support.AdminStamp(stored, "Y-m-d H:i"))
		assert.Equal(t, support.Stamp{}, support.StampTime(zone, nil, "Y-m-d H:i"))
		assert.Equal(t, support.Stamp{}, support.AdminStamp(nil, "Y-m-d H:i"))
	})
	withDisplayZone(t, "UTC", func() {
		stored := support.StoredTime(carbon.Parse("2026-12-04 20:30:00", "UTC"))
		assert.Equal(t, support.Stamp{Text: "2026-12-04 20:30", ISO: "2026-12-04T20:30:00Z"}, support.AdminStamp(stored, "Y-m-d H:i"))
	})
}

// A member's own zone wins; empty or unknown names fall back to the app's.
func TestMemberZoneFallsBackToTheApp(t *testing.T) {
	withDisplayZone(t, "Asia/Jakarta", func() {
		assert.Equal(t, "Asia/Jayapura", support.UserZone(&models.User{Timezone: "Asia/Jayapura"}).String())
		assert.Equal(t, "Asia/Jakarta", support.UserZone(&models.User{}).String())
		assert.Equal(t, "Asia/Jakarta", support.UserZone(&models.User{Timezone: "Mars/Base"}).String())
		assert.Equal(t, "Asia/Jakarta", support.UserZone(nil).String())
	})
}

func TestTimezoneChoicesCarryOffsets(t *testing.T) {
	choices := support.TimezoneChoices()
	assert.Len(t, choices, len(support.Timezones))
	assert.Equal(t, support.TimezoneChoice{Name: "UTC", Offset: "UTC+00:00"}, choices[0])
	found := map[string]string{}
	for _, choice := range choices {
		found[choice.Name] = choice.Offset
	}
	assert.Equal(t, "UTC+07:00", found["Asia/Jakarta"])
	assert.Equal(t, "UTC+05:30", found["Asia/Kolkata"])
	assert.Equal(t, "UTC+09:00", found["Asia/Jayapura"])
}
