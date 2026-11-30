package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"goravel/app/services"
)

func TestLogWindowContains(t *testing.T) {
	stamp := "2026-11-20 23:15:00.000"

	assert.True(t, services.LogWindow{}.Contains(stamp))
	assert.True(t, services.LogWindow{}.Contains("")) // no bounds: everything
	assert.False(t, services.LogWindow{From: "2026-11-20"}.Contains(""))

	assert.True(t, services.LogWindow{From: "2026-11-20", To: "2026-11-20"}.Contains(stamp))
	assert.False(t, services.LogWindow{From: "2026-11-21"}.Contains(stamp))
	assert.True(t, services.LogWindow{HourFrom: "22", HourTo: "02"}.Contains(stamp)) // wraps
	assert.True(t, services.LogWindow{HourFrom: "22", HourTo: "02"}.Contains("2026-11-20 01:59:00"))
	assert.False(t, services.LogWindow{HourFrom: "22", HourTo: "02"}.Contains("2026-11-20 12:00:00"))
	assert.True(t, services.LogWindow{HourTo: "23"}.Contains(stamp))
	assert.False(t, services.LogWindow{HourFrom: "08", HourTo: "17"}.Contains(stamp))
}
