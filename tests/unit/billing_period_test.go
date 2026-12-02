package unit

import (
	"testing"

	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/assert"

	"goravel/app/models"
	"goravel/app/services"
)

// Renewals keep the start day: Jan 31 → Feb 28 → Mar 31 → Apr 30, never
// stuck on the 28th.
func TestPeriodEndKeepsTheAnchorDay(t *testing.T) {
	end := carbon.Parse("2026-01-31 10:00:00")
	var got []string
	for range 4 {
		end = services.PeriodEnd(end, models.PeriodMonthly, 31)
		got = append(got, end.ToDateTimeString())
	}
	assert.Equal(t, []string{"2026-02-28 10:00:00", "2026-03-31 10:00:00", "2026-04-30 10:00:00", "2026-05-31 10:00:00"}, got)

	// A plain mid-month start is untouched.
	assert.Equal(t, "2026-02-15 00:00:00", services.PeriodEnd(carbon.Parse("2026-01-15"), models.PeriodMonthly, 15).ToDateTimeString())

	// Yearly from Feb 29 comes back to the 29th in the next leap year.
	leap := services.PeriodEnd(carbon.Parse("2028-02-29"), models.PeriodYearly, 29)
	assert.Equal(t, "2029-02-28", leap.ToDateString())
	for range 3 {
		leap = services.PeriodEnd(leap, models.PeriodYearly, 29)
	}
	assert.Equal(t, "2032-02-29", leap.ToDateString())
}
