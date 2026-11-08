package services

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/pquerna/otp/totp"
	"github.com/skip2/go-qrcode"

	"goravel/app/models"
	"goravel/app/support"
)

var (
	ErrTwoFactorNotEnabled  = errors.New("auth.two_factor.not_enabled")
	ErrTwoFactorNotPending  = errors.New("auth.two_factor.not_pending")
	ErrTwoFactorInvalidCode = errors.New("auth.two_factor.invalid_code")
)

// recoveryCodeCount is the number of single-use codes per batch (I16).
const recoveryCodeCount = 8

// TwoFactorAccount is the 2FA state shared by models.User and models.Admin (I16).
type TwoFactorAccount interface {
	TOTPState() (string, *carbon.DateTime, models.JSON)
	SetTOTPState(secret string, confirmedAt *carbon.DateTime, codes models.JSON)
}

type TwoFactorService struct {
}

func NewTwoFactorService() *TwoFactorService {
	return &TwoFactorService{}
}

// Setup mints a fresh TOTP secret — encrypted, unconfirmed until Confirm —
// and returns the raw secret with a QR data-URI (I16).
func (r *TwoFactorService) Setup(account TwoFactorAccount, email string) (string, string, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      NewSettingsService().String(nil, "app.name"),
		AccountName: email,
	})
	if err != nil {
		return "", "", fmt.Errorf("generate totp secret: %w", err)
	}

	encrypted, err := facades.Crypt().EncryptString(key.Secret())
	if err != nil {
		return "", "", fmt.Errorf("encrypt totp secret: %w", err)
	}

	if err := r.save(account, encrypted, nil, ""); err != nil {
		return "", "", err
	}

	png, err := qrcode.Encode(key.URL(), qrcode.Medium, 256)
	if err != nil {
		return "", "", fmt.Errorf("render totp qr: %w", err)
	}

	return key.Secret(), "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// Confirm verifies the first code before arming 2FA and mints the 8 single-use
// recovery codes, returned exactly once (I5, I16).
func (r *TwoFactorService) Confirm(account TwoFactorAccount, code string) ([]string, error) {
	raw, err := r.rawSecret(account)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, ErrTwoFactorNotPending
	}
	if !totp.Validate(strings.TrimSpace(code), raw) {
		return nil, ErrTwoFactorInvalidCode
	}

	raws, hashes := mintRecoveryCodes()

	encrypted, err := facades.Crypt().EncryptString(raw)
	if err != nil {
		return nil, fmt.Errorf("encrypt totp secret: %w", err)
	}
	if err := r.save(account, encrypted, carbon.NewDateTime(carbon.Now()), hashes); err != nil {
		return nil, err
	}

	return raws, nil
}

// Verify checks a TOTP code against the confirmed secret (±1 step window, I16).
func (r *TwoFactorService) Verify(account TwoFactorAccount, code string) error {
	secret, confirmedAt, _ := account.TOTPState()
	if secret == "" || confirmedAt == nil {
		return ErrTwoFactorNotEnabled
	}

	raw, err := r.rawSecret(account)
	if err != nil {
		return err
	}
	if !totp.Validate(strings.TrimSpace(code), raw) {
		return ErrTwoFactorInvalidCode
	}

	return nil
}

// VerifyRecovery consumes one single-use recovery code (I5, I16).
func (r *TwoFactorService) VerifyRecovery(account TwoFactorAccount, code string) error {
	secret, confirmedAt, codes := account.TOTPState()
	if secret == "" || confirmedAt == nil {
		return ErrTwoFactorNotEnabled
	}

	hash := support.HashToken(strings.ToLower(strings.TrimSpace(code)))
	list := decodeRecoveryCodes(codes)

	for i, existing := range list {
		if existing == hash {
			list = append(list[:i], list[i+1:]...)
			encoded, err := json.Marshal(list)
			if err != nil {
				return fmt.Errorf("encode recovery codes: %w", err)
			}

			return r.save(account, secret, confirmedAt, models.JSON(encoded))
		}
	}

	return ErrTwoFactorInvalidCode
}

// RegenerateRecovery mints a fresh batch; the old codes stop working (I16).
func (r *TwoFactorService) RegenerateRecovery(account TwoFactorAccount) ([]string, error) {
	secret, confirmedAt, _ := account.TOTPState()
	if secret == "" || confirmedAt == nil {
		return nil, ErrTwoFactorNotEnabled
	}

	raws, hashes := mintRecoveryCodes()
	if err := r.save(account, secret, confirmedAt, hashes); err != nil {
		return nil, err
	}

	return raws, nil
}

// Disable clears 2FA but only with a valid TOTP or recovery code (I16).
func (r *TwoFactorService) Disable(account TwoFactorAccount, code string) error {
	if _, confirmedAt, _ := account.TOTPState(); confirmedAt == nil {
		return ErrTwoFactorNotEnabled
	}

	if r.Verify(account, code) != nil && r.VerifyRecovery(account, code) != nil {
		return ErrTwoFactorInvalidCode
	}

	if err := r.save(account, "", nil, ""); err != nil {
		return err
	}

	// M12-3: the account holder hears about it (M11 catalog).
	if user, ok := account.(*models.User); ok {
		notify(user, "security.2fa_disabled", nil, map[string]any{"url": "/settings/two-factor"})
	}

	return nil
}

// save persists the 2FA columns (secret stored encrypted, I16).
func (r *TwoFactorService) save(account TwoFactorAccount, encryptedSecret string, confirmedAt *carbon.DateTime, codes models.JSON) error {
	account.SetTOTPState(encryptedSecret, confirmedAt, codes)
	if err := facades.Orm().Query().Save(account); err != nil {
		return fmt.Errorf("save two factor state: %w", err)
	}

	return nil
}

// rawSecret decrypts the stored secret; empty when 2FA was never set up.
func (r *TwoFactorService) rawSecret(account TwoFactorAccount) (string, error) {
	secret, _, _ := account.TOTPState()
	if secret == "" {
		return "", nil
	}

	raw, err := facades.Crypt().DecryptString(secret)
	if err != nil {
		return "", fmt.Errorf("decrypt totp secret: %w", err)
	}

	return raw, nil
}

// mintRecoveryCodes returns 8 raw codes and their SHA-256 hashes (I5, I16).
func mintRecoveryCodes() ([]string, models.JSON) {
	raws := make([]string, 0, recoveryCodeCount)
	hashes := make([]string, 0, recoveryCodeCount)

	for i := 0; i < recoveryCodeCount; i++ {
		buf := make([]byte, 8)
		_, _ = rand.Read(buf)

		raw := hex.EncodeToString(buf)
		raws = append(raws, raw)
		hashes = append(hashes, support.HashToken(raw))
	}

	encoded, err := json.Marshal(hashes)
	if err != nil {
		panic(fmt.Sprintf("encode recovery codes: %v", err))
	}

	return raws, models.JSON(encoded)
}

// decodeRecoveryCodes reads the stored hash list.
func decodeRecoveryCodes(raw models.JSON) []string {
	list := []string{}
	if raw == "" {
		return list
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []string{}
	}

	return list
}
