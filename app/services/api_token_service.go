package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

var (
	ErrTokenInvalid = errors.New("api.invalid_token")
	ErrTokenExpired = errors.New("api.expired_token")
	ErrTokenMissing = errors.New("api.token_missing")
	// ErrTokenTooLong: the expiry is past api.max_token_days.
	ErrTokenTooLong = errors.New("team.settings.api.expires_too_far")
)

// TokenLimitError: the team already holds limit working tokens.
type TokenLimitError struct {
	Limit int
}

func (e *TokenLimitError) Error() string {
	return "team.settings.api.limit_reached"
}

type ApiTokenService struct {
}

func NewApiTokenService() *ApiTokenService {
	return &ApiTokenService{}
}

// Create mints one team-scoped token: raw `sk_` + 32 random bytes hex, stored
// as SHA-256 only (I15). The raw value is returned exactly once. Creating
// requires the owner or manage_settings (I15).
func (r *ApiTokenService) Create(actor *models.User, team *models.Team, name string, expiresAt *carbon.DateTime) (string, *models.ApiToken, error) {
	if !Allows(AbilityManageSettings, team, actor) || !TeamAllows(nil, team, FeatureAPI) {
		return "", nil, ErrTeamForbidden
	}

	// Settings › Features › API may cap a token's lifetime: no expiry then
	// means the longest allowed one.
	if days := NewSettingsService().Int(nil, "api.max_token_days"); days > 0 {
		longest := carbon.Now().AddDays(days).EndOfDay()
		if expiresAt == nil {
			expiresAt = carbon.NewDateTime(longest)
		} else if expiresAt.Gt(longest) {
			return "", nil, ErrTokenTooLong
		}
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generate api token: %w", err)
	}

	raw := "sk_" + hex.EncodeToString(buf)
	token := models.ApiToken{
		UserID:    actor.ID,
		TeamID:    team.ID,
		Name:      name,
		TokenHash: support.HashToken(raw),
		ExpiresAt: expiresAt,
	}

	// Counted and created under the team row lock: two creates at once
	// cannot both take the last slot.
	limit := TeamLimit(team, LimitAPITokens)
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeam(tx, team.ID); err != nil {
			return err
		}
		active, err := activeTokensIn(tx, team)
		if err != nil {
			return fmt.Errorf("count active API tokens: %w", err)
		}
		if active >= int64(limit) {
			return &TokenLimitError{Limit: limit}
		}
		if err := tx.Create(&token); err != nil {
			return fmt.Errorf("create api token: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}

	// The creator hears about their new credential (M11 catalog, M14-3).
	notify(actor, "security.api_token_created",
		map[string]string{"name": name, "team": team.Name},
		map[string]any{"url": fmt.Sprintf("/teams/%d/settings/api", team.ID)})

	return raw, &token, nil
}

// Revoke retires one token (I15); same gate as Create and the token must
// belong to the team.
func (r *ApiTokenService) Revoke(actor *models.User, team *models.Team, token *models.ApiToken) error {
	if !Allows(AbilityManageSettings, team, actor) {
		return ErrTeamForbidden
	}
	if token.TeamID != team.ID {
		return ErrTokenInvalid
	}

	return r.revoke(token)
}

// RevokeForUser revokes every token a user holds inside one team — called when
// the membership ends (I15).
func (r *ApiTokenService) RevokeForUser(userID, teamID uint) error {
	return revokeTeamTokens(facades.Orm().Query(), userID, teamID)
}

func revokeTeamTokens(query orm.Query, userID, teamID uint) error {
	if _, err := query.Table("api_tokens").
		Where("user_id = ? AND team_id = ? AND revoked_at IS NULL", userID, teamID).
		Update("revoked_at", carbon.NewDateTime(carbon.Now())); err != nil {
		return fmt.Errorf("revoke api tokens: %w", err)
	}

	return nil
}

// Authenticate resolves a raw Bearer value to its row and owner (I15).
// Missing, unknown, revoked and expired tokens all report ErrTokenInvalid so
// nothing distinguishes them from the outside.
func (r *ApiTokenService) Authenticate(raw string) (*models.ApiToken, *models.User, error) {
	if raw == "" {
		return nil, nil, ErrTokenMissing
	}

	var token models.ApiToken
	if err := facades.Orm().Query().
		Where("token_hash", support.HashToken(raw)).
		First(&token); err != nil {
		return nil, nil, fmt.Errorf("find api token: %w", err)
	}

	if token.ID == 0 || token.RevokedAt != nil {
		return nil, nil, ErrTokenInvalid
	}
	if token.ExpiresAt != nil && token.ExpiresAt.Lt(carbon.Now()) {
		return nil, nil, ErrTokenExpired
	}

	var user models.User
	if err := facades.Orm().Query().Where("id", token.UserID).First(&user); err != nil {
		return nil, nil, fmt.Errorf("find api token owner: %w", err)
	}
	if user.ID == 0 || user.SuspendedAt != nil {
		return nil, nil, ErrTokenInvalid
	}

	return &token, &user, nil
}

// Touch stamps last_used_at (M14-1). Best effort: usage tracking must never
// fail a request.
//
// It writes only last_used_at, at most once a minute: a full-row Save on
// every API call was write amplification, and it could write a stale
// revoked_at back over a revoke that landed during the request.
func (r *ApiTokenService) Touch(token *models.ApiToken) {
	if token.LastUsedAt != nil && token.LastUsedAt.Gt(carbon.Now().SubMinute()) {
		return
	}
	now := carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Model(&models.ApiToken{}).Where("id", token.ID).Update("last_used_at", now); err != nil {
		facades.Log().Error(fmt.Sprintf("touch api token: %v", err))
		return
	}
	token.LastUsedAt = now
}

// revoke sets revoked_at on an active token.
func (r *ApiTokenService) revoke(token *models.ApiToken) error {
	if token.RevokedAt != nil {
		return nil
	}

	token.RevokedAt = carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Model(&models.ApiToken{}).Where("id", token.ID).WhereNull("revoked_at").
		Update("revoked_at", token.RevokedAt); err != nil {
		return fmt.Errorf("revoke api token: %w", err)
	}

	return nil
}

// List returns the team's tokens newest first (M14-3).
// Page is one page of the team's tokens, newest first, optionally by status
// (active | expired | revoked), and the total of that filter.
func (r *ApiTokenService) Page(team *models.Team, status string, limit, offset int) ([]models.ApiToken, int64) {
	now := carbon.NewDateTime(carbon.Now())
	query := func() orm.Query {
		q := facades.Orm().Query().Model(&models.ApiToken{}).Where("team_id", team.ID)
		switch status {
		case "revoked":
			q = q.WhereNotNull("revoked_at")
		case "expired":
			q = q.WhereNull("revoked_at").Where("expires_at IS NOT NULL AND expires_at <= ?", now)
		case "active":
			q = q.WhereNull("revoked_at").Where("(expires_at IS NULL OR expires_at > ?)", now)
		}
		return q
	}
	total, _ := query().Count()
	var tokens []models.ApiToken
	_ = query().OrderByDesc("id").Limit(limit).Offset(offset).Get(&tokens)

	return tokens, total
}

// ActiveCount is how many of the team's tokens still work (neither revoked
// nor expired); TeamLimit(team, LimitAPITokens) caps it.
func (r *ApiTokenService) ActiveCount(team *models.Team) int64 {
	total, err := activeTokensIn(facades.Orm().Query(), team)
	if err != nil {
		facades.Log().Error("count active API tokens: " + err.Error())
	}
	return total
}

func activeTokensIn(query orm.Query, team *models.Team) (int64, error) {
	return query.Model(&models.ApiToken{}).
		Where("team_id", team.ID).
		WhereNull("revoked_at").
		Where("(expires_at IS NULL OR expires_at > ?)", carbon.NewDateTime(carbon.Now())).
		Count()
}

// Count is how many tokens the team has (any status).
func (r *ApiTokenService) Count(team *models.Team) int64 {
	count, _ := facades.Orm().Query().Model(&models.ApiToken{}).Where("team_id", team.ID).Count()

	return count
}

func (r *ApiTokenService) List(team *models.Team) []models.ApiToken {
	var tokens []models.ApiToken
	if err := facades.Orm().Query().Where("team_id", team.ID).OrderByDesc("id").Get(&tokens); err != nil {
		return []models.ApiToken{}
	}

	return tokens
}
