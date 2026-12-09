package services

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cryptTestKey   = "0123456789abcdef0123456789abcdef"
	cryptTestOther = "fedcba9876543210fedcba9876543210"
)

func sealedBytes(t *testing.T, plain []byte, key string) []byte {
	var out bytes.Buffer
	require.NoError(t, sealBackup(&out, bytes.NewReader(plain), key))

	return out.Bytes()
}

func openedBytes(sealed []byte, keys ...string) ([]byte, error) {
	var out bytes.Buffer
	err := openBackup(&out, bytes.NewReader(sealed), keys)

	return out.Bytes(), err
}

// Every size round-trips; a zip filling its last chunk exactly ends with an
// empty final chunk.
func TestBackupSealRoundTrips(t *testing.T) {
	for _, size := range []int{0, 1, backupChunkSize - 1, backupChunkSize, backupChunkSize + 1, 3 * backupChunkSize} {
		plain := make([]byte, size)
		_, _ = rand.Read(plain)
		sealed := sealedBytes(t, plain, cryptTestKey)
		chunks := size/backupChunkSize + 1
		assert.Equal(t, backupHeaderSize+size+chunks*backupTagSize, len(sealed), size)
		assert.Equal(t, backupMagic, sealed[:8])

		opened, err := openedBytes(sealed, cryptTestOther, cryptTestKey)
		require.NoError(t, err, size)
		assert.True(t, bytes.Equal(plain, opened), size)
	}
}

// Cut at a chunk boundary, chunks swapped, a byte changed, or the wrong key:
// nothing opens.
func TestBackupSealRefusesTampering(t *testing.T) {
	plain := make([]byte, 2*backupChunkSize+100)
	_, _ = rand.Read(plain)
	sealed := sealedBytes(t, plain, cryptTestKey)
	full := backupChunkSize + backupTagSize
	first := sealed[backupHeaderSize : backupHeaderSize+full]
	second := sealed[backupHeaderSize+full : backupHeaderSize+2*full]

	swapped := append(append(append(bytes.Clone(sealed[:backupHeaderSize]), second...), first...), sealed[backupHeaderSize+2*full:]...)
	flipped := bytes.Clone(sealed)
	flipped[len(flipped)-1] ^= 1
	cases := map[string][]byte{
		"cut at a boundary": sealed[:backupHeaderSize+2*full],
		"cut mid chunk":     sealed[:len(sealed)-5],
		"swapped":           swapped,
		"flipped":           flipped,
		"trailing chunk":    append(bytes.Clone(sealed), second...),
	}
	for name, data := range cases {
		_, err := openedBytes(data, cryptTestKey)
		assert.ErrorIs(t, err, ErrBackupSeal, name)
	}
	_, err := openedBytes(sealed, cryptTestOther)
	assert.ErrorIs(t, err, ErrBackupSeal)
}

// The key is HMAC-SHA256(APP_KEY, "backup-archive").
func TestBackupArchiveKey(t *testing.T) {
	key := backupArchiveKey(cryptTestKey)
	assert.Equal(t, "e1e3b16eadb0bbaa4719b0a03c9d89da89f5b0e6a8c5d84a578a1dc34aefdd16", hex.EncodeToString(key))
	assert.NotEqual(t, key, backupArchiveKey(cryptTestOther))
}
