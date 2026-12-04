package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"goravel/app/support"
)

func TestResolveClientIP(t *testing.T) {
	trusted := support.ParseTrustedProxies([]string{"10.0.0.0/8", " 127.0.0.1 ", "not-an-ip", "::1"})
	assert.Len(t, trusted, 3)

	// Not from a trusted proxy: the header is ignored, whatever it says.
	assert.Equal(t, "203.0.113.5", support.ResolveClientIP("203.0.113.5", "X-Real-IP", "1.1.1.1", trusted))

	// X-Real-IP set by the proxy; a value that is no IP falls back.
	assert.Equal(t, "198.51.100.7", support.ResolveClientIP("127.0.0.1", "X-Real-IP", " 198.51.100.7 ", trusted))
	assert.Equal(t, "127.0.0.1", support.ResolveClientIP("127.0.0.1", "X-Real-IP", "evil, 1.2.3.4", trusted))
	assert.Equal(t, "127.0.0.1", support.ResolveClientIP("127.0.0.1", "X-Real-IP", "", trusted))

	// X-Forwarded-For: the client controls the left part, our proxies append
	// on the right. The rightmost entry that is not a trusted proxy wins.
	assert.Equal(t, "198.51.100.7", support.ResolveClientIP("10.0.0.2", "X-Forwarded-For", "6.6.6.6, 198.51.100.7", trusted))
	assert.Equal(t, "198.51.100.7", support.ResolveClientIP("10.0.0.2", "x-forwarded-for", "6.6.6.6, 198.51.100.7, 10.0.0.9", trusted))
	assert.Equal(t, "10.0.0.2", support.ResolveClientIP("10.0.0.2", "X-Forwarded-For", "6.6.6.6, garbage", trusted))
	assert.Equal(t, "10.0.0.2", support.ResolveClientIP("10.0.0.2", "X-Forwarded-For", "10.0.0.5", trusted))
	assert.Equal(t, "2001:db8::1", support.ResolveClientIP("::1", "X-Forwarded-For", "2001:db8::1", trusted))
}
