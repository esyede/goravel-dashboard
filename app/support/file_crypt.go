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

func fileKey(appKey, purpose string) []byte {
	sum := sha256.Sum256([]byte("file-crypt:" + purpose + ":" + appKey))
	return sum[:]
}

// EncryptFile seals plain with the purpose's key.
func EncryptFile(purpose string, plain []byte) ([]byte, error) {
	return EncryptFileWithKey(facades.Config().GetString("app.key"), purpose, plain)
}

// DecryptFile opens data sealed by EncryptFile with the same purpose.
func DecryptFile(purpose string, data []byte) ([]byte, error) {
	return DecryptFileWithKey(facades.Config().GetString("app.key"), purpose, data)
}

// EncryptFileWithKey is EncryptFile under an explicit APP_KEY (rotation).
func EncryptFileWithKey(appKey, purpose string, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(fileKey(appKey, purpose))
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

// DecryptFileWithKey is DecryptFile under an explicit APP_KEY (rotation).
func DecryptFileWithKey(appKey, purpose string, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(fileKey(appKey, purpose))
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
