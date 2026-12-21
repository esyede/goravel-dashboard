package unit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goravel/app/services"
)

// A monthly reminder keeps its day: the 31st runs on the last day of a
// short month and returns to the 31st after it.
func TestMonthlyRemindersKeepTheirDayAfterShortMonths(t *testing.T) {
	at := func(value string) time.Time {
		parsed, err := time.Parse(time.RFC3339, value)
		require.NoError(t, err)
		return parsed
	}
	start := at("2027-01-31T09:00:00Z")
	next := func(after string) time.Time {
		run := services.NextReminderRun(start, "Asia/Jakarta", "monthly", at(after))
		require.NotNil(t, run)
		return run.UTC()
	}

	assert.Equal(t, start, next("2027-01-01T00:00:00Z"))
	assert.Equal(t, at("2027-02-28T09:00:00Z"), next("2027-01-31T09:00:00Z"))
	assert.Equal(t, at("2027-03-31T09:00:00Z"), next("2027-02-28T09:00:00Z"))
	assert.Equal(t, at("2027-06-30T09:00:00Z"), next("2027-06-15T00:00:00Z"))
	assert.Nil(t, services.NextReminderRun(start, "UTC", "once", at("2027-02-01T00:00:00Z")))
}

// Daily and weekly reminders follow the wall clock of their zone.
func TestRepeatingRemindersStepFromTheirStart(t *testing.T) {
	start := time.Date(2027, 3, 1, 2, 0, 0, 0, time.UTC)
	daily := services.NextReminderRun(start, "UTC", "daily", start.Add(50*time.Hour))
	require.NotNil(t, daily)
	assert.Equal(t, start.Add(72*time.Hour), daily.UTC())
	weekly := services.NextReminderRun(start, "UTC", "weekly", start)
	require.NotNil(t, weekly)
	assert.Equal(t, start.Add(7*24*time.Hour), weekly.UTC())
}
