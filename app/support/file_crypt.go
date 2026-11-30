package support

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/goravel/framework/facades"
)

// File encryption at rest (KYC documents): AES-256-GCM with a key derived
// from APP_KEY and a purpose label, so the same APP_KEY never encrypts two
// kinds of data with one key. Output is nonce || ciphertext.

func fileKey(purpose string) []byte {
	sum := sha256.Sum256([]byte("file-crypt:" + purpose + ":" + facades.Config().GetString("app.key")))
	return sum[:]
}

// EncryptFile seals plain with the purpose's key.
func EncryptFile(purpose string, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(fileKey(purpose))
	if err != nil {
		return nil, fmt.Errorf("file cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("file gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("file nonce: %w", err)
	}

	return gcm.Seal(nonce, nonce, plain, nil), nil
}

// DecryptFile opens data sealed by EncryptFile with the same purpose.
func DecryptFile(purpose string, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(fileKey(purpose))
	if err != nil {
		return nil, fmt.Errorf("file cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("file gcm: %w", err)
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("file crypt: data too short")
	}

	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
}
