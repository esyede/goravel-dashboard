package services

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/skip2/go-qrcode"

	"goravel/app/models"
	"goravel/app/support"
)

var (
	ErrTwoFactorNotEnabled  = errors.New("auth.two_factor.not_enabled")
	ErrTwoFactorNotPending  = errors.New("auth.two_factor.not_pending")
	ErrTwoFactorInvalidCode = errors.New("auth.two_factor.invalid_code")
	ErrTwoFactorAlreadyOn   = errors.New("auth.two_factor.already_enabled")
)

// totpPeriod is the TOTP step length in seconds (RFC 6238 default).
const totpPeriod = 30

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
	// Re-running setup would silently disarm 2FA; disabling needs a code (I16).
	if _, confirmedAt, _ := account.TOTPState(); confirmedAt != nil {
		return "", "", ErrTwoFactorAlreadyOn
	}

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

	// Re-checked under the lock: a setup page left open must not replace a
	// secret confirmed from another tab, which would turn 2FA off.
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		_, lockedAt, err := lockedTOTP(tx, account)
		if err != nil {
			return err
		}
		if lockedAt != nil {
			return ErrTwoFactorAlreadyOn
		}
		return r.save(tx, account, encrypted, nil, "")
	})
	if err != nil {
		return "", "", err
	}

	qr, err := renderQR(key.URL())
	if err != nil {
		return "", "", err
	}

	return key.Secret(), qr, nil
}

// PendingSetup re-renders the unconfirmed secret after a wrong confirm code,
// so the entry already scanned into the authenticator keeps working (I16).
func (r *TwoFactorService) PendingSetup(account TwoFactorAccount, email string) (string, string, error) {
	if _, confirmedAt, _ := account.TOTPState(); confirmedAt != nil {
		return "", "", ErrTwoFactorAlreadyOn
	}

	raw, err := r.rawSecret(account)
	if err != nil {
		return "", "", err
	}
	if raw == "" {
		return "", "", ErrTwoFactorNotPending
	}

	issuer := NewSettingsService().String(nil, "app.name")
	link := url.URL{
		Scheme: "otpauth",
		Host:   "totp",
		Path:   "/" + issuer + ":" + email,
		RawQuery: url.Values{
			"secret": {raw}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"},
		}.Encode(),
	}

	qr, err := renderQR(link.String())
	if err != nil {
		return "", "", err
	}

	return raw, qr, nil
}

// renderQR encodes an otpauth URL as a PNG data URI.
func renderQR(link string) (string, error) {
	png, err := qrcode.Encode(link, qrcode.Medium, 256)
	if err != nil {
		return "", fmt.Errorf("render totp qr: %w", err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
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
	if err := r.acceptCode(account, raw, code); err != nil {
		return nil, err
	}

	raws, hashes := mintRecoveryCodes()
	encrypted, err := facades.Crypt().EncryptString(raw)
	if err != nil {
		return nil, fmt.Errorf("encrypt totp secret: %w", err)
	}
	// A setup run meanwhile (another tab) replaced the secret the code was
	// checked against; that one is armed only by its own code.
	stored, _, _ := account.TOTPState()
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		lockedSecret, lockedAt, err := lockedTOTP(tx, account)
		if err != nil {
			return err
		}
		if lockedAt != nil {
			return ErrTwoFactorAlreadyOn
		}
		if lockedSecret != stored {
			return ErrTwoFactorNotPending
		}
		return r.save(tx, account, encrypted, carbon.NewDateTime(carbon.Now()), hashes)
	})
	if err != nil {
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

	return r.acceptCode(account, raw, code)
}

// acceptCode validates a TOTP code (±1 step window) and burns its time step:
// a code captured in transit cannot be replayed inside the window (I16).
func (r *TwoFactorService) acceptCode(account TwoFactorAccount, raw, code string) error {
	code = strings.TrimSpace(code)
	now := time.Now()

	var step int64
	for _, offset := range []int64{-1, 0, 1} {
		at := now.Add(time.Duration(offset*totpPeriod) * time.Second)
		expected, err := totp.GenerateCodeCustom(raw, at, totp.ValidateOpts{
			Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
		})
		if err == nil && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			step = at.Unix() / totpPeriod
		}
	}
	if step == 0 {
		return ErrTwoFactorInvalidCode
	}

	table, id := "users", uint(0)
	switch typed := account.(type) {
	case *models.User:
		id = typed.ID
	case *models.Admin:
		table, id = "admins", typed.ID
	}

	result, err := facades.Orm().Query().Table(table).
		Where("id = ? AND COALESCE(totp_last_step, 0) < ?", id, step).
		Update("totp_last_step", step)
	if err != nil {
		return fmt.Errorf("burn totp step: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrTwoFactorInvalidCode
	}

	return nil
}

// VerifyAny accepts a current app code or a recovery code. A failure that is
// not about the code (the database) is returned as it is.
func (r *TwoFactorService) VerifyAny(account TwoFactorAccount, code string) error {
	err := r.Verify(account, code)
	if errors.Is(err, ErrTwoFactorInvalidCode) {
		return r.VerifyRecovery(account, code)
	}

	return err
}

// VerifyRecovery consumes one single-use recovery code (I5, I16).
func (r *TwoFactorService) VerifyRecovery(account TwoFactorAccount, code string) error {
	secret, confirmedAt, codes := account.TOTPState()
	if secret == "" || confirmedAt == nil {
		return ErrTwoFactorNotEnabled
	}

	hash := support.HashToken(strings.ToLower(strings.TrimSpace(code)))
	if !slices.Contains(decodeRecoveryCodes(codes), hash) {
		return ErrTwoFactorInvalidCode
	}

	// Spend the code under a row lock on a fresh read, writing only the
	// codes column: two requests racing with the same code cannot both
	// pass, and a stale in-memory account cannot resurrect spent codes.
	table, id := twoFactorTable(account)
	var remaining models.JSON
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var row struct {
			RecoveryCodes models.JSON `gorm:"column:recovery_codes"`
		}
		if err := tx.Table(table).Select("recovery_codes").Where("id", id).LockForUpdate().Scan(&row); err != nil {
			return err
		}
		list := decodeRecoveryCodes(row.RecoveryCodes)
		i := slices.Index(list, hash)
		if i < 0 {
			return ErrTwoFactorInvalidCode
		}
		encoded, err := json.Marshal(slices.Delete(list, i, i+1))
		if err != nil {
			return fmt.Errorf("encode recovery codes: %w", err)
		}
		remaining = models.JSON(encoded)
		_, err = tx.Table(table).Where("id", id).Update("recovery_codes", remaining)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrTwoFactorInvalidCode) {
			return err
		}
		return fmt.Errorf("spend recovery code: %w", err)
	}
	account.SetTOTPState(secret, confirmedAt, remaining)

	return nil
}

// twoFactorTable is the table and id behind an account.
func twoFactorTable(account TwoFactorAccount) (string, uint) {
	switch typed := account.(type) {
	case *models.Admin:
		return "admins", typed.ID
	case *models.User:
		return "users", typed.ID
	}

	return "users", 0
}

// RegenerateRecovery mints a fresh batch; the old codes stop working (I16).
// It needs a current app code: a session alone must not be able to mint
// codes that would then disable 2FA or pass the login challenge.
func (r *TwoFactorService) RegenerateRecovery(account TwoFactorAccount, code string) ([]string, error) {
	secret, confirmedAt, _ := account.TOTPState()
	if secret == "" || confirmedAt == nil {
		return nil, ErrTwoFactorNotEnabled
	}
	if err := r.Verify(account, code); err != nil {
		return nil, err
	}

	raws, hashes := mintRecoveryCodes()
	// Re-read under the lock: writing back this request's copy would re-arm
	// 2FA that another tab turned off meanwhile.
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		lockedSecret, lockedAt, err := lockedTOTP(tx, account)
		if err != nil {
			return err
		}
		if lockedAt == nil || lockedSecret != secret {
			return ErrTwoFactorNotEnabled
		}
		return r.save(tx, account, lockedSecret, lockedAt, hashes)
	})
	if err != nil {
		return nil, err
	}

	return raws, nil
}

// Disable clears 2FA but only with a valid TOTP or recovery code (I16).
func (r *TwoFactorService) Disable(account TwoFactorAccount, code string) error {
	if _, confirmedAt, _ := account.TOTPState(); confirmedAt == nil {
		return ErrTwoFactorNotEnabled
	}

	if err := r.VerifyAny(account, code); err != nil {
		return err
	}

	// Passkeys stand in for the app code only while 2FA is armed: they go
	// with it, in one transaction.
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := r.save(tx, account, "", nil, ""); err != nil {
			return err
		}
		column, id := passkeyColumn(account)
		if _, err := tx.Where(column, id).Delete(&models.Passkey{}); err != nil {
			return fmt.Errorf("delete passkeys: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// M12-3: the account holder hears about it (M11 catalog).
	if user, ok := account.(*models.User); ok {
		notify(user, "security.2fa_disabled", nil, map[string]any{"url": "/settings/two-factor"})
	}

	return nil
}

// save persists the 2FA columns (secret stored encrypted, I16), and only
// those: a full-row save would write back the rest of the account as read
// at the start of the request, undoing a suspension made meanwhile.
func (r *TwoFactorService) save(query orm.Query, account TwoFactorAccount, encryptedSecret string, confirmedAt *carbon.DateTime, codes models.JSON) error {
	account.SetTOTPState(encryptedSecret, confirmedAt, codes)
	table, id := twoFactorTable(account)
	if _, err := query.Table(table).Where("id", id).Update(map[string]any{
		"totp_secret": encryptedSecret, "totp_confirmed_at": confirmedAt, "recovery_codes": codes,
		"updated_at": carbon.NewDateTime(carbon.Now()),
	}); err != nil {
		return fmt.Errorf("save two factor state: %w", err)
	}

	return nil
}

// lockedTOTP reads the stored (encrypted) secret and confirmation time
// under a row lock.
func lockedTOTP(tx orm.Query, account TwoFactorAccount) (string, *carbon.DateTime, error) {
	table, id := twoFactorTable(account)
	var row struct {
		TOTPSecret      string           `gorm:"column:totp_secret"`
		TOTPConfirmedAt *carbon.DateTime `gorm:"column:totp_confirmed_at"`
	}
	if err := tx.Table(table).Select("totp_secret", "totp_confirmed_at").Where("id", id).LockForUpdate().Scan(&row); err != nil {
		return "", nil, fmt.Errorf("read two factor state: %w", err)
	}

	return row.TOTPSecret, row.TOTPConfirmedAt, nil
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

// SetupErrorKey maps a Setup failure to its flash key (lang key or generic).
func SetupErrorKey(err error) string {
	if errors.Is(err, ErrTwoFactorAlreadyOn) {
		return err.Error()
	}

	return "app.errors.server"
}
