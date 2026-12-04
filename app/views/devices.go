package views

import (
	"time"

	"goravel/app/models"
	"goravel/app/support"
)

// DeviceRows maps device rows for the views (times in zone); current marks
// this session's.
func DeviceRows(rows []models.UserDevice, current uint, zone *time.Location) []DeviceRow {
	out := make([]DeviceRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, DeviceRow{
			ID: row.ID, Browser: row.Browser, OS: row.OS, IP: row.IP, UserAgent: row.UserAgent,
			SignedIn: support.StampTime(zone, row.CreatedAt, "Y-m-d H:i"), LastSeen: support.StampTime(zone, row.LastSeenAt, "Y-m-d H:i"),
			Current: row.ID == current,
		})
	}

	return out
}
