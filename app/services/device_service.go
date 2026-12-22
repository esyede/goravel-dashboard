package services

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// Devices: every member sign-in is a row in user_devices and the session
// keeps its id. Members see their devices and sign any of them out; a
// signed-out device's session ends on its next request (middleware
// Authenticate → CheckDevice). A sign-in from a kind of device the account
// has never used (browser + OS) sends an email and an in-app notification
// with a one-time "this wasn't me" link. Impersonation never touches devices.

// DeviceSessionKey holds the member's device row id in the session.
const DeviceSessionKey = "device.id"

// deviceSeenEvery throttles last_seen_at writes.
const deviceSeenEvery = 5 * 60 // seconds

var ErrDeviceNotFound = errors.New("devices.not_found")

type DeviceService struct{}

func NewDeviceService() *DeviceService {
	return &DeviceService{}
}

// DeviceName is "Chrome on macOS".
func DeviceName(row *models.UserDevice) string {
	return row.Browser + " · " + row.OS
}

// Register records a sign-in on this request's device and remembers it in
// the session. alert sends the new-device email + notification when the
// browser/OS pair is new for an account that already had devices (never on
// the very first sign-in). It also enforces the device limit.
func (r *DeviceService) Register(ctx http.Context, user *models.User, alert bool) (*models.UserDevice, error) {
	ua := ctx.Request().Header("User-Agent")
	browser, os := support.ParseUserAgent(ua)
	fingerprint := browser + "|" + os

	row := models.UserDevice{
		UserID: user.ID, Browser: browser, OS: os, Fingerprint: fingerprint,
		UserAgent: ua, IP: support.ClientIP(ctx), LastSeenAt: carbon.NewDateTime(carbon.Now()),
	}
	var known, seen int64
	// Sign-ins of one account run one at a time, so the counts and the limit
	// see each other's rows.
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var locked models.User
		if err := tx.Where("id", user.ID).LockForUpdate().First(&locked); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		var err error
		if known, err = tx.Model(&models.UserDevice{}).Where("user_id", user.ID).Where("fingerprint", fingerprint).Count(); err != nil {
			return fmt.Errorf("count devices: %w", err)
		}
		if seen, err = tx.Model(&models.UserDevice{}).Where("user_id", user.ID).Count(); err != nil {
			return fmt.Errorf("count devices: %w", err)
		}
		if err := tx.Create(&row); err != nil {
			return fmt.Errorf("create device: %w", err)
		}

		return enforceDeviceLimit(tx, user, row.ID)
	})
	if err != nil {
		return nil, err
	}
	ctx.Request().Session().Put(DeviceSessionKey, row.ID)

	if alert && seen > 0 && known == 0 {
		raw, err := r.IssueRevokeToken(&row)
		if err != nil {
			return &row, err
		}
		r.alert(user, &row, raw)
	}

	return &row, nil
}

// IssueRevokeToken gives the device a one-time "this wasn't me" token (only
// its hash is stored) and returns the raw value for the email link.
func (r *DeviceService) IssueRevokeToken(row *models.UserDevice) (string, error) {
	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}
	if _, err := facades.Orm().Query().Model(&models.UserDevice{}).Where("id", row.ID).Update("revoke_token_hash", hash); err != nil {
		return "", fmt.Errorf("device token: %w", err)
	}
	row.RevokeTokenHash = &hash

	return raw, nil
}

// alert sends the new-device email and in-app notification; failures are
// logged, never block the sign-in.
func (r *DeviceService) alert(user *models.User, row *models.UserDevice, raw string) {
	link := support.Link("/devices/revoke/", raw)
	zone := support.MemberZone(user.Timezone)
	data := map[string]string{
		"device": DeviceName(row), "ip": row.IP,
		"time": support.FormatTime(zone, row.CreatedAt, "Y-m-d H:i:s") + " " + zone.String(), "link": link,
	}
	if err := NewMailService().Send("auth.new_device", user.Locale, user.Email, data); err != nil {
		facades.Log().Error("new device mail: " + err.Error())
	}
	notify(user, "security.new_device", map[string]string{"device": DeviceName(row), "ip": row.IP}, map[string]any{"url": "/settings/devices"})
}

// enforceDeviceLimit signs out the least recently used devices beyond the
// admin's limit (limits.devices, 0 = unlimited), never the one just
// registered.
func enforceDeviceLimit(tx orm.Query, user *models.User, keep uint) error {
	limit := NewSettingsService().Int(nil, "limits.devices")
	if limit <= 0 {
		return nil
	}
	// Most recently used first: keep limit-1 of them besides keep.
	var others []uint
	if err := tx.Model(&models.UserDevice{}).Where("user_id", user.ID).WhereNull("revoked_at").Where("id <> ?", keep).
		OrderByDesc("last_seen_at").OrderByDesc("id").Pluck("id", &others); err != nil {
		return fmt.Errorf("list devices: %w", err)
	}
	if len(others) < limit {
		return nil
	}
	if _, err := tx.Model(&models.UserDevice{}).Where("id IN ?", others[limit-1:]).
		Update(map[string]any{"revoked_at": carbon.NewDateTime(carbon.Now()), "revoke_token_hash": nil}); err != nil {
		return fmt.Errorf("revoke devices: %w", err)
	}

	return nil
}

// CheckDevice runs on every member request: false means the device was
// signed out (the caller ends the session); an error says nothing about it. A session from before devices
// were tracked is registered quietly.
func (r *DeviceService) CheckDevice(ctx http.Context, user *models.User) (bool, error) {
	id, ok := sessionDeviceID(ctx)
	if !ok {
		r.registerSession(ctx, user)
		return true, nil
	}

	var row models.UserDevice
	if err := facades.Orm().Query().Where("id", id).Where("user_id", user.ID).First(&row); err != nil {
		return false, fmt.Errorf("check device %d: %w", id, err)
	}
	if row.ID == 0 || row.RevokedAt != nil {
		return false, nil
	}
	if row.LastSeenAt == nil || row.LastSeenAt.Lt(carbon.Now().SubSeconds(deviceSeenEvery)) {
		if _, err := facades.Orm().Query().Model(&models.UserDevice{}).Where("id", row.ID).
			Update(map[string]any{"last_seen_at": carbon.NewDateTime(carbon.Now()), "ip": support.ClientIP(ctx)}); err != nil {
			facades.Log().Warning(fmt.Sprintf("device %d last seen: %v", row.ID, err))
		}
	}

	return true, nil
}

// registerSession registers a session that has no device yet.
func (r *DeviceService) registerSession(ctx http.Context, user *models.User) {
	session := ctx.Request().Session()
	if session == nil {
		_, _ = r.Register(ctx, user, false)
		return
	}
	id, ok := RegisterDeviceOnce(session.GetID(), func() (uint, error) {
		row, err := r.Register(ctx, user, false)
		if err != nil {
			return 0, err
		}
		return row.ID, nil
	})
	if ok {
		session.Put(DeviceSessionKey, id)
	}
}

// RegisterDeviceOnce runs register once for a session and hands every
// request of it the same device id: a session's first requests may run
// together, and the session each one saves is its own copy, so the id is
// shared under a lock on the session. Both live in the locks table, not
// the cache: on the default memory store two instances would each have
// their own. ok is false when another request of the session is still at
// it (the next one picks the device up) or register failed.
func RegisterDeviceOnce(sessionID string, register func() (uint, error)) (uint, bool) {
	key := "device:session:" + support.HashToken(sessionID)
	if id := deviceSessionMemo(key); id > 0 {
		return id, true
	}
	lock := NewDBLock(key+":lock", 10*time.Second)
	for deadline := time.Now().Add(5 * time.Second); !lock.Get(); {
		if time.Now().After(deadline) {
			return 0, false
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop := lock.KeepAlive()
	defer func() {
		stop()
		lock.Release()
	}()
	if id := deviceSessionMemo(key); id > 0 {
		return id, true
	}
	id, err := register()
	if err != nil {
		return 0, false
	}
	if err := rememberDeviceSession(key, id); err != nil {
		facades.Log().Warning(fmt.Sprintf("device session %d: %v", id, err))
	}

	return id, true
}

const deviceSessionMemoTTL = 10 * time.Minute

func deviceSessionMemo(key string) uint {
	var rows []struct{ Owner string }
	if err := facades.Orm().Query().Table("locks").Select("owner").Where("name", key).
		Where("expires_at >= ?", carbon.NewDateTime(carbon.Now())).Get(&rows); err != nil || len(rows) == 0 {
		return 0
	}
	id, _ := strconv.ParseUint(rows[0].Owner, 10, 64)

	return uint(id)
}

func rememberDeviceSession(key string, id uint) error {
	if _, err := facades.Orm().Query().Table("locks").Where("name", key).Delete(); err != nil {
		return err
	}
	_, err := facades.DB().Table("locks").Insert(map[string]any{
		"name": key, "owner": strconv.FormatUint(uint64(id), 10),
		"expires_at": carbon.NewDateTime(carbon.Now().AddSeconds(int(deviceSessionMemoTTL.Seconds()))),
	})

	return err
}

// CurrentDeviceID is the session's device row id (0 when none).
func CurrentDeviceID(ctx http.Context) uint {
	id, _ := sessionDeviceID(ctx)
	return id
}

func sessionDeviceID(ctx http.Context) (uint, bool) {
	session := ctx.Request().Session()
	if session == nil {
		return 0, false
	}
	switch id := session.Get(DeviceSessionKey).(type) {
	case uint:
		return id, id > 0
	case int:
		return uint(id), id > 0
	case int64:
		return uint(id), id > 0
	case float64:
		return uint(id), id > 0
	case uint64:
		return uint(id), id > 0
	}

	return 0, false
}

// Active lists the user's signed-in devices, most recently used first.
func (r *DeviceService) Active(user *models.User) ([]models.UserDevice, error) {
	var rows []models.UserDevice
	err := facades.Orm().Query().Where("user_id", user.ID).WhereNull("revoked_at").
		OrderByDesc("last_seen_at").OrderByDesc("id").Get(&rows)

	return rows, err
}

// Revoke signs one of the user's devices out.
func (r *DeviceService) Revoke(user *models.User, id uint) (*models.UserDevice, error) {
	return r.revokeFirst(facades.Orm().Query().Where("id", id).Where("user_id", user.ID))
}

// RevokeOthers signs out every device of the user but keep; returns how many.
func (r *DeviceService) RevokeOthers(user *models.User, keep uint) (int, error) {
	result, err := facades.Orm().Query().Model(&models.UserDevice{}).
		Where("user_id", user.ID).WhereNull("revoked_at").Where("id <> ?", keep).
		Update(map[string]any{"revoked_at": carbon.NewDateTime(carbon.Now()), "revoke_token_hash": nil})
	if err != nil {
		return 0, fmt.Errorf("revoke devices: %w", err)
	}

	return int(result.RowsAffected), nil
}

// RevokeByToken handles the "this wasn't me" email link (one use).
func (r *DeviceService) RevokeByToken(raw string) (*models.UserDevice, error) {
	return r.revokeFirst(facades.Orm().Query().Where("revoke_token_hash", support.HashToken(raw)))
}

// FindByToken loads the device behind a "this wasn't me" link, if still active.
func (r *DeviceService) FindByToken(raw string) (*models.UserDevice, error) {
	var row models.UserDevice
	if err := facades.Orm().Query().Where("revoke_token_hash", support.HashToken(raw)).WhereNull("revoked_at").First(&row); err != nil || row.ID == 0 {
		return nil, ErrDeviceNotFound
	}

	return &row, nil
}

// revokeFirst signs out the active device query finds (ErrDeviceNotFound).
func (r *DeviceService) revokeFirst(query orm.Query) (*models.UserDevice, error) {
	var row models.UserDevice
	if err := query.WhereNull("revoked_at").First(&row); err != nil {
		return nil, fmt.Errorf("find device: %w", err)
	}
	if row.ID == 0 {
		return nil, ErrDeviceNotFound
	}
	now := carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Model(&models.UserDevice{}).Where("id", row.ID).
		Update(map[string]any{"revoked_at": now, "revoke_token_hash": nil}); err != nil {
		return nil, fmt.Errorf("revoke device %d: %w", row.ID, err)
	}
	row.RevokedAt = now

	return &row, nil
}
