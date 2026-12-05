package bootstrap

import (
	"time"

	"github.com/goravel/framework/foundation"

	"goravel/config"
)

func Boot() {
	// The process works in UTC whatever the server's TZ. Postgres hands
	// timestamptz values back in time.Local (pgx has no other default and
	// the driver offers no setting for it), so on a server set to, say,
	// Asia/Jakarta every time read back carried +07:00 while everything
	// else here (storage, SQLite, MySQL, carbon) is UTC. Instants do not
	// change; pages convert to their display zone explicitly.
	time.Local = time.UTC

	app := foundation.NewApplication()

	// Bootstrap the application
	app.Boot()

	// Bootstrap the config.
	config.Boot()
}
