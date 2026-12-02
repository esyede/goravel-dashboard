package support

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// KeyCipher is Goravel's string encryption (facades.Crypt) with an explicit
// key instead of APP_KEY: AES-GCM, a 12-byte IV, and base64 of the JSON
// {"iv": …, "value": …}. Key rotation uses it to read with the old key and
// write with the new one.
type KeyCipher struct {
	gcm cipher.AEAD
}

// ErrAppKeyLength: AES keys are 16, 24 or 32 bytes (as APP_KEY must be).
var ErrAppKeyLength = errors.New("app key must be 16, 24 or 32 bytes")

func NewKeyCipher(key string) (*KeyCipher, error) {
	if n := len(key); n != 16 && n != 24 && n != 32 {
		return nil, ErrAppKeyLength
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &KeyCipher{gcm: gcm}, nil
}

type keyCipherPayload struct {
	IV    []byte `json:"iv"`
	Value []byte `json:"value"`
}

func (r *KeyCipher) EncryptString(value string) (string, error) {
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(keyCipherPayload{IV: iv, Value: r.gcm.Seal(nil, iv, []byte(value), nil)})
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(encoded), nil
}

func (r *KeyCipher) DecryptString(payload string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", err
	}
	var decoded keyCipherPayload
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "", err
	}
	if len(decoded.IV) != 12 {
		return "", fmt.Errorf("crypt: bad iv")
	}
	plain, err := r.gcm.Open(nil, decoded.IV, decoded.Value, nil)
	if err != nil {
		return "", err
	}

	return string(plain), nil
}
