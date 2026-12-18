package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// ErrMcpTokenInvalid: unknown, expired, or its admin suspended; nothing
// tells them apart.
var ErrMcpTokenInvalid = errors.New("mcp.invalid_token")

// CreateMcpToken mints a token for the read-only MCP endpoint that lasts
// mcp.token_days; sqlAccess lets it run read-only SQL too. The raw `mcp_…`
// value is returned exactly once.
func CreateMcpToken(admin *models.Admin, name string, sqlAccess bool) (string, *models.AdminMcpToken, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generate mcp token: %w", err)
	}
	raw := "mcp_" + hex.EncodeToString(buf)
	days := NewSettingsService().Int(nil, "mcp.token_days")
	token := models.AdminMcpToken{
		AdminID:   admin.ID,
		Name:      name,
		TokenHash: support.HashToken(raw),
		ExpiresAt: carbon.NewDateTime(carbon.Now().AddDays(days)),
		SqlAccess: sqlAccess,
	}
	if err := facades.Orm().Query().Create(&token); err != nil {
		return "", nil, fmt.Errorf("create mcp token: %w", err)
	}

	return raw, &token, nil
}

// AuthenticateMcpToken finds the token and admin behind a Bearer value.
func AuthenticateMcpToken(raw string) (*models.AdminMcpToken, *models.Admin, error) {
	if !strings.HasPrefix(raw, "mcp_") {
		return nil, nil, ErrMcpTokenInvalid
	}
	var token models.AdminMcpToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&token); err != nil || token.ID == 0 {
		return nil, nil, ErrMcpTokenInvalid
	}
	if token.ExpiresAt == nil || token.ExpiresAt.Lt(carbon.Now()) {
		return nil, nil, ErrMcpTokenInvalid
	}
	var admin models.Admin
	if err := facades.Orm().Query().Where("id", token.AdminID).First(&admin); err != nil || admin.ID == 0 || admin.SuspendedAt != nil {
		return nil, nil, ErrMcpTokenInvalid
	}

	return &token, &admin, nil
}

// TouchMcpToken stamps last_used_at, at most once a minute.
func TouchMcpToken(token *models.AdminMcpToken) {
	if token.LastUsedAt != nil && token.LastUsedAt.Gt(carbon.Now().SubMinute()) {
		return
	}
	now := carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Model(&models.AdminMcpToken{}).Where("id", token.ID).Update("last_used_at", now); err != nil {
		facades.Log().Error(fmt.Sprintf("touch mcp token: %v", err))
	}
}
