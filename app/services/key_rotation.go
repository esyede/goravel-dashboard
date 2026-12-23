package services

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/support"
)

// KeyRotation re-encrypts everything sealed with APP_KEY under a new key:
// secret settings, 2FA (TOTP) secrets and KYC files. Hashed data (magic
// links, API tokens, invitations, recovery codes) does not depend on the
// key.
//
// It is built to run on a live database without weighing on it:
//   - rows are read in small id-ordered batches (keyset, no OFFSET) with a
//     pause between batches, KYC files one at a time — memory stays flat;
//   - nothing is held in one long transaction: each row is updated on its
//     own, only if it still holds the value that was read;
//   - it is safe to run again: a value already under the new key is left
//     as it is, so an interrupted run just continues, and a second run
//     after the restart picks up anything written with the old key
//     meanwhile.
type KeyRotation struct {
	Old, New string        // APP_KEY values
	DryRun   bool          // count only, write nothing
	Batch    int           // rows per query (default 200)
	Pause    time.Duration // between batches (default 20ms)

	oldCipher, newCipher *support.KeyCipher
}

// RotationCount is what happened to one kind of data.
type RotationCount struct {
	Rotated int // re-encrypted under the new key (or would be, dry run)
	Current int // already under the new key
	Failed  int // readable with neither key: left untouched
}

// RotationResult counts per kind: settings, users, admins, kyc_files.
type RotationResult map[string]*RotationCount

var (
	ErrRotationSameKey = errors.New("the old and the new APP_KEY are the same")
	// ErrRotationOldKey: the first encrypted value found opens with neither
	// key, so OLD_APP_KEY is wrong; nothing was changed.
	ErrRotationOldKey = errors.New("OLD_APP_KEY does not decrypt the stored data")
)

type rotationStatus int

const (
	rotationRotated rotationStatus = iota
	rotationCurrent
	rotationFailed
)

func (r *KeyRotation) init() error {
	if r.Old == r.New {
		return ErrRotationSameKey
	}
	var err error
	if r.oldCipher, err = support.NewKeyCipher(r.Old); err != nil {
		return fmt.Errorf("OLD_APP_KEY: %w", err)
	}
	if r.newCipher, err = support.NewKeyCipher(r.New); err != nil {
		return fmt.Errorf("APP_KEY: %w", err)
	}
	if r.Batch <= 0 {
		r.Batch = 200
	}
	if r.Pause < 0 {
		r.Pause = 0
	}

	return nil
}

// Run rotates (or, dry run, counts) every kind of encrypted data.
func (r *KeyRotation) Run() (RotationResult, error) {
	if err := r.init(); err != nil {
		return nil, err
	}
	if err := r.probe(); err != nil {
		return nil, err
	}

	result := RotationResult{}
	steps := []struct {
		name string
		run  func(*RotationCount) error
	}{
		{"settings", r.settings},
		{"users", func(count *RotationCount) error { return r.totp("users", count) }},
		{"admins", func(count *RotationCount) error { return r.totp("admins", count) }},
		{"kyc_files", r.kycFiles},
	}
	for _, step := range steps {
		count := &RotationCount{}
		result[step.name] = count
		if err := step.run(count); err != nil {
			return result, fmt.Errorf("%s: %w", step.name, err)
		}
	}
	if !r.DryRun {
		ForgetSettingsCache()
	}

	return result, nil
}

// rotateString re-encrypts one value (or tells it is current / unreadable).
func (r *KeyRotation) rotateString(sealed string) (string, rotationStatus) {
	plain, err := r.oldCipher.DecryptString(sealed)
	if err != nil {
		if _, err := r.newCipher.DecryptString(sealed); err == nil {
			return sealed, rotationCurrent
		}
		return "", rotationFailed
	}
	fresh, err := r.newCipher.EncryptString(plain)
	if err != nil {
		return "", rotationFailed
	}

	return fresh, rotationRotated
}

// probe checks the old key on the first encrypted value it finds, so a
// wrong OLD_APP_KEY stops the run before anything is written.
func (r *KeyRotation) probe() error {
	check := func(sealed string) error {
		if _, status := r.rotateString(sealed); status == rotationFailed {
			return ErrRotationOldKey
		}
		return nil
	}
	for _, table := range []string{"users", "admins"} {
		var row struct {
			TOTPSecret string `gorm:"column:totp_secret"`
		}
		if err := facades.Orm().Query().Table(table).Select("totp_secret").Where("totp_secret <> ''").OrderBy("id").Limit(1).Scan(&row); err != nil {
			return fmt.Errorf("read %s: %w", table, err)
		}
		if row.TOTPSecret != "" {
			return check(row.TOTPSecret)
		}
	}
	rows, err := r.secretRows()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if value := decodeSettingValue(row.Value); value != "" {
			return check(value)
		}
	}

	return nil
}

func (r *KeyRotation) secretRows() ([]models.Setting, error) {
	keys := []string{}
	for key, field := range settingSpecs {
		if field.Kind == KindSecret {
			keys = append(keys, key)
		}
	}
	var rows []models.Setting
	if len(keys) > 0 {
		if err := facades.Orm().Query().WhereIn("key", stringsToAny(keys)).OrderBy("id").Get(&rows); err != nil {
			return nil, fmt.Errorf("read secret settings: %w", err)
		}
	}

	return rows, nil
}

// settings: the few secret rows (one query).
func (r *KeyRotation) settings(count *RotationCount) error {
	rows, err := r.secretRows()
	if err != nil {
		return err
	}
	for _, row := range rows {
		sealed := decodeSettingValue(row.Value)
		if sealed == "" {
			continue
		}
		fresh, status := r.rotateString(sealed)
		if !r.tally(count, status) || r.DryRun {
			continue
		}
		encoded, err := json.Marshal(fresh)
		if err != nil {
			return err
		}
		// Only if unchanged since read: a secret saved meanwhile is already
		// under the new key.
		err = facades.Orm().Transaction(func(tx orm.Query) error {
			var current models.Setting
			if err := tx.Model(&models.Setting{}).Where("id", row.ID).LockForUpdate().First(&current); err != nil {
				return err
			}
			if current.ID == 0 || decodeSettingValue(current.Value) != sealed {
				return nil
			}
			_, err := tx.Model(&models.Setting{}).Where("id", row.ID).Update("value", models.JSON(encoded))
			return err
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// totp: users' or admins' 2FA secrets, in batches.
func (r *KeyRotation) totp(table string, count *RotationCount) error {
	lastID := uint(0)
	for {
		var rows []struct {
			ID         uint
			TOTPSecret string `gorm:"column:totp_secret"`
		}
		if err := facades.Orm().Query().Table(table).Select("id", "totp_secret").
			Where("id > ? AND totp_secret <> ''", lastID).OrderBy("id").Limit(r.Batch).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			fresh, status := r.rotateString(row.TOTPSecret)
			if !r.tally(count, status) || r.DryRun {
				continue
			}
			// Only if unchanged since read (the user may have re-enrolled).
			if _, err := facades.Orm().Query().Table(table).Where("id = ? AND totp_secret = ?", row.ID, row.TOTPSecret).
				Update("totp_secret", fresh); err != nil {
				return err
			}
		}
		if len(rows) < r.Batch {
			return nil
		}
		lastID = rows[len(rows)-1].ID
		time.Sleep(r.Pause)
	}
}

// kycFiles: every submission's two photos, one file at a time.
func (r *KeyRotation) kycFiles(count *RotationCount) error {
	lastID := uint(0)
	for {
		var rows []struct {
			ID           uint
			DocumentFile string
			SelfieFile   string
		}
		if err := facades.Orm().Query().Table("kyc_submissions").Select("id", "document_file", "selfie_file").
			Where("id > ?", lastID).OrderBy("id").Limit(r.Batch).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			for _, name := range []string{row.DocumentFile, row.SelfieFile} {
				if name == "" {
					continue
				}
				if err := r.kycFile(row.ID, name, count); err != nil {
					return err
				}
			}
		}
		if len(rows) < r.Batch {
			return nil
		}
		lastID = rows[len(rows)-1].ID
		time.Sleep(r.Pause)
	}
}

func (r *KeyRotation) kycFile(id uint, name string, count *RotationCount) error {
	sealed, err := getUpload(KYCFolder, name)
	if errors.Is(err, errUploadMissing) {
		return nil // removed meanwhile (account deleted)
	}
	if err != nil {
		return err
	}
	plain, err := support.DecryptFileWithKey(r.Old, kycCryptPurpose, sealed)
	if err != nil {
		status := rotationFailed
		if _, err := support.DecryptFileWithKey(r.New, kycCryptPurpose, sealed); err == nil {
			status = rotationCurrent
		}
		r.tally(count, status)
		return nil
	}
	count.Rotated++
	if r.DryRun {
		return nil
	}
	fresh, err := support.EncryptFileWithKey(r.New, kycCryptPurpose, plain)
	if err != nil {
		return err
	}
	disk, err := Disk(UploadDiskName())
	if err != nil {
		return err
	}
	// Temp file + move (a rename on the local disk): a reader never sees a
	// half-written photo. The temp name is per run, so two rotations at
	// once never move each other's file.
	key, tmp := UploadKey(KYCFolder, name), UploadKey(KYCFolder, "."+name+"."+rand.Text()+".rotate")
	if err := disk.Put(tmp, string(fresh)); err != nil {
		return err
	}
	if err := disk.Move(tmp, key); err != nil {
		_ = disk.Delete(tmp)
		return err
	}
	// The submission may have been deleted while the file was rewritten;
	// the rewrite must not bring the file back.
	used, err := facades.Orm().Query().Table("kyc_submissions").
		Where("id = ? AND (document_file = ? OR selfie_file = ?)", id, name, name).Exists()
	if err != nil {
		return err
	}
	if !used {
		return disk.Delete(key)
	}

	return nil
}

// tally counts status and reports whether the value needs writing.
func (r *KeyRotation) tally(count *RotationCount, status rotationStatus) bool {
	switch status {
	case rotationRotated:
		count.Rotated++
		return true
	case rotationCurrent:
		count.Current++
	default:
		count.Failed++
	}

	return false
}

func stringsToAny(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}

	return out
}
