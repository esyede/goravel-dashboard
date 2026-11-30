package views

import (
	"goravel/app/models"
	"goravel/app/support"
)

// DeviceRows maps device rows for the views; current marks this session's.
func DeviceRows(rows []models.UserDevice, current uint) []DeviceRow {
	out := make([]DeviceRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, DeviceRow{
			ID: row.ID, Browser: row.Browser, OS: row.OS, IP: row.IP, UserAgent: row.UserAgent,
			SignedIn: support.FormatTime(row.CreatedAt, "Y-m-d H:i"), LastSeen: support.FormatTime(row.LastSeenAt, "Y-m-d H:i"),
			Current: row.ID == current,
		})
	}

	return out
}
