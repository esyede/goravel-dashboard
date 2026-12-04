package unit

import (
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goravel/app/support"
	_ "goravel/tests"
)

// The Fiber app goravel/fiber builds is reachable and takes the deadlines
// (a goravel/fiber upgrade that moves it fails here, not in production).
func TestServerTimeoutsReachTheFiberServer(t *testing.T) {
	defaults := support.ConfiguredServerTimeouts()
	assert.Equal(t, support.ServerTimeouts{Read: 60 * time.Second, Idle: 120 * time.Second}, defaults)

	original, err := support.FiberServerTimeouts(facades.Route())
	require.NoError(t, err)
	defer func() { _ = support.ApplyServerTimeouts(facades.Route(), original) }()

	want := support.ServerTimeouts{Read: 7 * time.Second, Idle: 9 * time.Second, Write: 11 * time.Second}
	require.NoError(t, support.ApplyServerTimeouts(facades.Route(), want))
	got, err := support.FiberServerTimeouts(facades.Route())
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
