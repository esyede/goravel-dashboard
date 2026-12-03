package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"goravel/app/console/commands"
)

// A .env that `serve` creates is pointed at the SQLite development database:
// keys are rewritten where they exist and appended where they do not.
func TestDevEnvFile(t *testing.T) {
	assert.Equal(t,
		"APP_ENV=local\nDB_CONNECTION=sqlite\nDB_DATABASE=storage/dev.sqlite\n",
		commands.DevEnvFile("APP_ENV=local\nDB_CONNECTION=postgres\nDB_DATABASE=goravel\n"))

	assert.Equal(t,
		"APP_KEY=x\nDB_CONNECTION=sqlite\nDB_DATABASE=storage/dev.sqlite",
		commands.DevEnvFile("APP_KEY=x"))
}

// EnvValue reads one key (unquoted); an empty APP_KEY counts as missing.
func TestEnvValue(t *testing.T) {
	content := "APP_KEY=\r\nDB_CONNECTION=\"mysql\"\nDB_DATABASE=app_db\n"
	assert.Equal(t, "mysql", commands.EnvValue(content, "DB_CONNECTION"))
	assert.Equal(t, "app_db", commands.EnvValue(content, "DB_DATABASE"))
	assert.Equal(t, "", commands.EnvValue(content, "DB_HOST"))
	assert.False(t, commands.HasAppKey(content))
	assert.True(t, commands.HasAppKey("APP_KEY=base64:abc"))
}
