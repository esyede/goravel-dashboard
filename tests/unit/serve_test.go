package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"goravel/app/console/commands"
)

// `serve` points .env at the SQLite development database: keys are rewritten
// where they exist and appended where they do not.
func TestDevEnvFile(t *testing.T) {
	assert.Equal(t,
		"APP_ENV=local\nDB_CONNECTION=sqlite\nDB_DATABASE=storage/dev.sqlite\n",
		commands.DevEnvFile("APP_ENV=local\nDB_CONNECTION=postgres\nDB_DATABASE=goravel\n"))

	assert.Equal(t,
		"APP_KEY=x\nDB_CONNECTION=sqlite\nDB_DATABASE=storage/dev.sqlite",
		commands.DevEnvFile("APP_KEY=x"))
}
