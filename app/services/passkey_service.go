package services

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

var (
	ErrPasskeyNone     = errors.New("auth.two_factor.passkey_none")
	ErrPasskeyFailed   = errors.New("auth.two_factor.passkey_failed")
	ErrPasskeyNotFound = errors.New("settings.two_factor.passkey_not_found")
	ErrPasskeyLimit    = errors.New("settings.two_factor.passkey_limit")
)

// passkeyLimit caps the passkeys of one account.
const passkeyLimit = 10

// PasskeyEnabled reports whether passkeys may be added. Like the 2FA switch
// it hides enrolment only: registered passkeys keep passing the challenge.
func PasskeyEnabled(ctx http.Context) bool {
	return TwoFactorEnabled(ctx) && NewSettingsService().Bool(ctx, "security.passkey_enabled")
}

type PasskeyService struct {
}

func NewPasskeyService() *PasskeyService {
	return &PasskeyService{}
}

// passkeyOwner adapts an account to webauthn.User.
type passkeyOwner struct {
	kind        string
	id          uint
	email       string
	credentials []webauthn.Credential
	stored      map[string]string // credential_id: the record as read
}

func (o *passkeyOwner) WebAuthnID() []byte {
	return []byte(o.kind + ":" + strconv.FormatUint(uint64(o.id), 10))
}

func (o *passkeyOwner) WebAuthnName() string {
	return o.email
}

func (o *passkeyOwner) WebAuthnDisplayName() string {
	return o.email
}

func (o *passkeyOwner) WebAuthnCredentials() []webauthn.Credential {
	return o.credentials
}

// relyingParty is the WebAuthn config for APP_URL: the browser binds every
// passkey to this host, so changing the domain orphans existing passkeys.
func relyingParty() (*webauthn.WebAuthn, error) {
	base, err := url.Parse(facades.Config().GetString("http.url", "http://localhost"))
	if err != nil || base.Hostname() == "" {
		return nil, fmt.Errorf("passkey: APP_URL is not a valid URL")
	}

	return webauthn.New(&webauthn.Config{
		RPID:          base.Hostname(),
		RPDisplayName: NewSettingsService().String(nil, "app.name"),
		RPOrigins:     []string{base.Scheme + "://" + base.Host},
	})
}

// List returns the account's passkeys, oldest first.
func (r *PasskeyService) List(account TwoFactorAccount) []models.Passkey {
	column, id := passkeyColumn(account)
	var rows []models.Passkey
	if err := facades.Orm().Query().Where(column, id).OrderBy("id").Get(&rows); err != nil {
		facades.Log().Error(fmt.Sprintf("list passkeys: %v", err))
	}

	return rows
}

// Count is the number of passkeys of the account.
func (r *PasskeyService) Count(account TwoFactorAccount) int64 {
	column, id := passkeyColumn(account)
	count, _ := facades.Orm().Query().Model(&models.Passkey{}).Where(column, id).Count()

	return count
}

// BeginRegistration returns the browser's creation options and the session
// state FinishRegistration needs. Passkeys add to an armed 2FA only.
func (r *PasskeyService) BeginRegistration(account TwoFactorAccount) ([]byte, string, error) {
	if _, confirmedAt, _ := account.TOTPState(); confirmedAt == nil {
		return nil, "", ErrTwoFactorNotEnabled
	}
	if r.Count(account) >= passkeyLimit {
		return nil, "", ErrPasskeyLimit
	}
	rp, err := relyingParty()
	if err != nil {
		return nil, "", err
	}
	owner, err := r.owner(account)
	if err != nil {
		return nil, "", err
	}

	creation, session, err := rp.BeginRegistration(owner,
		webauthn.WithExclusions(webauthn.Credentials(owner.credentials).CredentialDescriptors()),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
	)
	if err != nil {
		return nil, "", fmt.Errorf("begin passkey registration: %w", err)
	}

	return encodeCeremony(creation, session)
}

// FinishRegistration verifies the browser's answer and stores the passkey.
func (r *PasskeyService) FinishRegistration(account TwoFactorAccount, state string, response []byte, name string) (*models.Passkey, error) {
	session, err := decodeSession(state)
	if err != nil {
		return nil, ErrPasskeyFailed
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, ErrPasskeyFailed
	}
	rp, err := relyingParty()
	if err != nil {
		return nil, err
	}
	owner, err := r.owner(account)
	if err != nil {
		return nil, err
	}
	credential, err := rp.CreateCredential(owner, session, parsed)
	if err != nil {
		return nil, ErrPasskeyFailed
	}

	record, err := json.Marshal(credential)
	if err != nil {
		return nil, fmt.Errorf("encode passkey: %w", err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Passkey"
	}
	if len([]rune(name)) > 100 {
		name = string([]rune(name)[:100])
	}

	row := models.Passkey{
		Name:         name,
		CredentialID: base64.RawURLEncoding.EncodeToString(credential.ID),
		Credential:   string(record),
	}
	switch owner.kind {
	case "admin":
		row.AdminID = &owner.id
	default:
		row.UserID = &owner.id
	}
	// Re-checked under the account lock: 2FA may have been turned off (and
	// its passkeys deleted) in another tab since the ceremony began, and two
	// finishes at once must not pass the limit.
	column, id := passkeyColumn(account)
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		if _, confirmedAt, err := lockedTOTP(tx, account); err != nil {
			return err
		} else if confirmedAt == nil {
			return ErrTwoFactorNotEnabled
		}
		count, err := tx.Model(&models.Passkey{}).Where(column, id).Count()
		if err != nil {
			return err
		}
		if count >= passkeyLimit {
			return ErrPasskeyLimit
		}
		taken, err := tx.Model(&models.Passkey{}).Where("credential_id", row.CredentialID).Exists()
		if err != nil {
			return err
		}
		if taken {
			return ErrPasskeyFailed
		}

		return tx.Create(&row)
	})
	if errors.Is(err, ErrTwoFactorNotEnabled) || errors.Is(err, ErrPasskeyLimit) || errors.Is(err, ErrPasskeyFailed) {
		return nil, err
	}
	if err != nil {
		// Two finishes of one credential at once: the unique index refused
		// the second.
		if taken, _ := facades.Orm().Query().Model(&models.Passkey{}).Where("credential_id", row.CredentialID).Exists(); taken {
			return nil, ErrPasskeyFailed
		}
		return nil, fmt.Errorf("save passkey: %w", err)
	}

	return &row, nil
}

// BeginLogin returns the assertion options for the 2FA challenge.
func (r *PasskeyService) BeginLogin(account TwoFactorAccount) ([]byte, string, error) {
	owner, err := r.owner(account)
	if err != nil {
		return nil, "", err
	}
	if len(owner.credentials) == 0 {
		return nil, "", ErrPasskeyNone
	}
	rp, err := relyingParty()
	if err != nil {
		return nil, "", err
	}

	assertion, session, err := rp.BeginLogin(owner)
	if err != nil {
		return nil, "", fmt.Errorf("begin passkey login: %w", err)
	}

	return encodeCeremony(assertion, session)
}

// FinishLogin verifies a signed challenge and records the new sign count;
// an authenticator that looks cloned (sign count went back) is refused.
func (r *PasskeyService) FinishLogin(account TwoFactorAccount, state string, response []byte) error {
	session, err := decodeSession(state)
	if err != nil {
		return ErrPasskeyFailed
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return ErrPasskeyFailed
	}
	rp, err := relyingParty()
	if err != nil {
		return err
	}
	owner, err := r.owner(account)
	if err != nil {
		return err
	}
	credential, err := rp.ValidateLogin(owner, session, parsed)
	if err != nil || credential.Authenticator.CloneWarning {
		return ErrPasskeyFailed
	}

	record, err := json.Marshal(credential)
	if err != nil {
		return fmt.Errorf("encode passkey: %w", err)
	}
	// Only over the record the answer was checked against: of two sign-ins
	// with one answer (a replay) or one count (a clone), one passes, and a
	// passkey deleted meanwhile signs no one in.
	column, id := passkeyColumn(account)
	credentialID := base64.RawURLEncoding.EncodeToString(credential.ID)
	result, err := facades.Orm().Query().Model(&models.Passkey{}).
		Where(column+" = ? AND credential_id = ? AND credential = ?", id, credentialID, owner.stored[credentialID]).
		Update(map[string]any{"credential": string(record), "last_used_at": carbon.NewDateTime(carbon.Now())})
	if err != nil {
		return fmt.Errorf("update passkey: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrPasskeyFailed
	}

	return nil
}

// Delete removes one passkey of the account.
func (r *PasskeyService) Delete(account TwoFactorAccount, passkeyID uint) (*models.Passkey, error) {
	column, id := passkeyColumn(account)
	var row models.Passkey
	if err := facades.Orm().Query().Where(column+" = ? AND id = ?", id, passkeyID).FirstOrFail(&row); err != nil {
		return nil, ErrPasskeyNotFound
	}
	if _, err := facades.Orm().Query().Where("id", row.ID).Delete(&models.Passkey{}); err != nil {
		return nil, fmt.Errorf("delete passkey: %w", err)
	}

	return &row, nil
}

// DeleteAll removes every passkey of the account (2FA turned off).
func (r *PasskeyService) DeleteAll(account TwoFactorAccount) error {
	column, id := passkeyColumn(account)
	if _, err := facades.Orm().Query().Where(column, id).Delete(&models.Passkey{}); err != nil {
		return fmt.Errorf("delete passkeys: %w", err)
	}

	return nil
}

func (r *PasskeyService) owner(account TwoFactorAccount) (*passkeyOwner, error) {
	owner := &passkeyOwner{credentials: []webauthn.Credential{}, stored: map[string]string{}}
	switch typed := account.(type) {
	case *models.Admin:
		owner.kind, owner.id, owner.email = "admin", typed.ID, typed.Email
	case *models.User:
		owner.kind, owner.id, owner.email = "user", typed.ID, typed.Email
	default:
		return nil, fmt.Errorf("passkey: unknown account type")
	}

	for _, row := range r.List(account) {
		var credential webauthn.Credential
		if err := json.Unmarshal([]byte(row.Credential), &credential); err != nil {
			facades.Log().Error(fmt.Sprintf("decode passkey %d: %v", row.ID, err))
			continue
		}
		owner.credentials = append(owner.credentials, credential)
		owner.stored[row.CredentialID] = row.Credential
	}

	return owner, nil
}

// passkeyColumn is the owner column and id behind an account.
func passkeyColumn(account TwoFactorAccount) (string, uint) {
	table, id := twoFactorTable(account)
	if table == "admins" {
		return "admin_id", id
	}

	return "user_id", id
}

func encodeCeremony(options any, session *webauthn.SessionData) ([]byte, string, error) {
	body, err := json.Marshal(options)
	if err != nil {
		return nil, "", fmt.Errorf("encode passkey options: %w", err)
	}
	state, err := json.Marshal(session)
	if err != nil {
		return nil, "", fmt.Errorf("encode passkey session: %w", err)
	}

	return body, string(state), nil
}

func decodeSession(state string) (webauthn.SessionData, error) {
	var session webauthn.SessionData
	if state == "" {
		return session, ErrPasskeyFailed
	}
	if err := json.Unmarshal([]byte(state), &session); err != nil {
		return session, ErrPasskeyFailed
	}

	return session, nil
}
