package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// KYC: members upload a photo of their ID document and a selfie holding it; an
// admin approves or rejects with a reason. The status is
// informational only (badge, admin filters) — nothing is blocked. Files are
// encrypted at rest (support.EncryptFile) in the kyc folder of the uploads
// disk (storage.go) and are only ever served to admins.

var (
	ErrKYCNotFound      = errors.New("kyc.not_found")
	ErrKYCAlreadyActive = errors.New("kyc.already_active") // pending or approved
	ErrKYCNotPending    = errors.New("kyc.not_pending")
)

// KYC file limits and accepted formats (sniffed from the bytes, not trusted
// from the client).
func KYCMaxFileBytes() int {
	return NewSettingsService().Int(nil, "kyc.max_upload_mb") << 20
}

const kycCryptPurpose = "kyc"

// KYCInput is a submission: the ID document photo and the selfie, as raw bytes.
type KYCInput struct {
	Document []byte
	Selfie   []byte
}

type KYCService struct{}

func NewKYCService() *KYCService {
	return &KYCService{}
}

// Latest is the user's newest submission (their current status), nil if none.
func (r *KYCService) Latest(user *models.User) *models.KycSubmission {
	var row models.KycSubmission
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").First(&row); err != nil || row.ID == 0 {
		return nil
	}

	return &row
}

// Status is the user's KYC status: none, pending, approved or rejected.
// One indexed lookup of the status column only (it runs on every page).
func (r *KYCService) Status(user *models.User) string {
	var row struct{ Status string }
	if err := facades.Orm().Query().Table("kyc_submissions").Select("status").Where("user_id", user.ID).
		OrderByDesc("id").Limit(1).Scan(&row); err != nil || row.Status == "" {
		return "none"
	}

	return row.Status
}

// Find loads one submission by id.
func (r *KYCService) Find(id uint) (*models.KycSubmission, error) {
	var row models.KycSubmission
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&row); err != nil {
		return nil, ErrKYCNotFound
	}

	return &row, nil
}

// SniffKYCFile checks one upload (the ID "document" or the "selfie"): size
// and real content type (JPG, PNG or WebP). It returns the content type or
// a lang key.
func SniffKYCFile(kind string, data []byte) (string, string) {
	mime, problem := support.SniffImage(data, KYCMaxFileBytes())
	if problem != "" {
		return "", kycImageProblems[problem]
	}

	return mime, ""
}

var kycImageProblems = map[string]string{
	support.ImageMissing:  "kyc.errors.file_required",
	support.ImageTooLarge: "kyc.errors.file_too_large",
	support.ImageBadType:  "kyc.errors.file_type",
}

// Submit stores a new pending submission. A user with a pending or approved
// submission cannot submit again; after a rejection they can.
func (r *KYCService) Submit(user *models.User, input KYCInput) (*models.KycSubmission, error) {
	if latest := r.Latest(user); latest != nil && latest.Status != models.KYCRejected {
		return nil, ErrKYCAlreadyActive
	}

	documentMime, problem := SniffKYCFile("document", input.Document)
	if problem != "" {
		return nil, errors.New(problem)
	}
	selfieMime, problem := SniffKYCFile("selfie", input.Selfie)
	if problem != "" {
		return nil, errors.New(problem)
	}

	documentFile, err := r.storeFile(input.Document)
	if err != nil {
		return nil, err
	}
	selfieFile, err := r.storeFile(input.Selfie)
	if err != nil {
		r.removeFile(documentFile)
		return nil, err
	}

	row := models.KycSubmission{
		UserID: user.ID, Status: models.KYCPending,
		DocumentFile: documentFile, DocumentMime: documentMime,
		SelfieFile: selfieFile, SelfieMime: selfieMime,
	}
	// Checked again under the user row lock: a double submit stores one
	// pending submission, not two.
	err = facades.Orm().Transaction(func(tx orm.Query) error {
		var locked models.User
		if err := tx.Where("id", user.ID).LockForUpdate().FirstOrFail(&locked); err != nil {
			return err
		}
		var latest models.KycSubmission
		if err := tx.Where("user_id", user.ID).OrderByDesc("id").First(&latest); err != nil {
			return err
		}
		if latest.ID != 0 && latest.Status != models.KYCRejected {
			return ErrKYCAlreadyActive
		}
		if err := tx.Create(&row); err != nil {
			return fmt.Errorf("create kyc submission: %w", err)
		}
		return nil
	})
	if err != nil {
		r.removeFile(documentFile)
		r.removeFile(selfieFile)
		return nil, err
	}

	return &row, nil
}

// Approve marks a pending submission approved and notifies the member.
func (r *KYCService) Approve(admin *models.Admin, row *models.KycSubmission) error {
	return r.review(admin, row, models.KYCApproved, "")
}

// RejectionReasons are the choices of the reject dialog: the KYC feature's
// list, one per line, or defaults (the standard list in the admin's
// language) while it is empty.
func (r *KYCService) RejectionReasons(ctx http.Context, defaults string) []string {
	text := NewSettingsService().String(ctx, "kyc.rejection_reasons")
	if strings.TrimSpace(text) == "" {
		text = defaults
	}
	reasons := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			reasons = append(reasons, line)
		}
	}

	return reasons
}

// Reject marks a pending submission rejected with a reason the member sees.
func (r *KYCService) Reject(admin *models.Admin, row *models.KycSubmission, reason string) error {
	return r.review(admin, row, models.KYCRejected, reason)
}

func (r *KYCService) review(admin *models.Admin, row *models.KycSubmission, status, reason string) error {
	if row.Status != models.KYCPending {
		return ErrKYCNotPending
	}

	var rejection *string
	if reason != "" {
		rejection = &reason
	}
	reviewedAt := carbon.NewDateTime(carbon.Now())
	// Claim the review with a conditional update: two admins deciding the
	// same submission at once cannot both win (and the member never gets
	// both an approval and a rejection).
	result, err := facades.Orm().Query().Model(&models.KycSubmission{}).
		Where("id", row.ID).Where("status", models.KYCPending).
		Update(map[string]any{"status": status, "reviewed_by": admin.ID, "reviewed_at": reviewedAt, "rejection_reason": rejection})
	if err != nil {
		return fmt.Errorf("review kyc submission: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrKYCNotPending
	}
	row.Status, row.ReviewedBy, row.ReviewedAt, row.RejectionReason = status, &admin.ID, reviewedAt, rejection

	if user := userByID(row.UserID); user != nil {
		notify(user, "kyc."+status, map[string]string{"reason": reason}, map[string]any{"url": "/settings/kyc"})
	}

	return nil
}

// File decrypts a submission's "document" or "selfie" and returns it with
// its content type.
func (r *KYCService) File(row *models.KycSubmission, kind string) ([]byte, string, error) {
	name, mime := row.DocumentFile, row.DocumentMime
	if kind == "selfie" {
		name, mime = row.SelfieFile, row.SelfieMime
	}
	sealed, err := getUpload(KYCFolder, name)
	if err != nil {
		return nil, "", fmt.Errorf("read kyc file: %w", err)
	}
	plain, err := support.DecryptFile(kycCryptPurpose, sealed)
	if err != nil {
		return nil, "", fmt.Errorf("decrypt kyc file: %w", err)
	}

	return plain, mime, nil
}

// DeleteForUser removes every submission and file of the user (account
// deletion, I17). Rows would cascade with the user; the files would not.
func (r *KYCService) DeleteForUser(user *models.User) error {
	files, err := r.deleteRows(facades.Orm().Query(), user)
	if err != nil {
		return err
	}
	for _, name := range files {
		r.removeFile(name)
	}

	return nil
}

// deleteRows deletes the user's submissions through query and returns the
// files to remove once that is committed.
func (r *KYCService) deleteRows(query orm.Query, user *models.User) ([]string, error) {
	var rows []models.KycSubmission
	if err := query.Where("user_id", user.ID).Get(&rows); err != nil {
		return nil, fmt.Errorf("list kyc submissions: %w", err)
	}
	if _, err := query.Where("user_id", user.ID).Delete(&models.KycSubmission{}); err != nil {
		return nil, fmt.Errorf("delete kyc submissions: %w", err)
	}
	files := make([]string, 0, 2*len(rows))
	for _, row := range rows {
		files = append(files, row.DocumentFile, row.SelfieFile)
	}

	return files, nil
}

// ExportRows is the user's KYC history for the data export (no images).
func (r *KYCService) ExportRows(user *models.User) []map[string]any {
	var rows []models.KycSubmission
	_ = facades.Orm().Query().Where("user_id", user.ID).OrderByDesc("id").Get(&rows)

	zone := support.MemberZone(user.Timezone)
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"status": row.Status, "rejection_reason": row.RejectionReason, "submitted_at": support.ExportTime(zone, row.CreatedAt), "reviewed_at": support.ExportTime(zone, row.ReviewedAt),
		})
	}

	return out
}

// storeFile encrypts data into a new random file name in KYCFolder.
func (r *KYCService) storeFile(data []byte) (string, error) {
	sealed, err := support.EncryptFile(kycCryptPurpose, data)
	if err != nil {
		return "", err
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("kyc file name: %w", err)
	}
	name := hex.EncodeToString(random) + ".bin"
	if err := putUpload(KYCFolder, name, sealed); err != nil {
		return "", fmt.Errorf("write kyc file: %w", err)
	}

	return name, nil
}

func (r *KYCService) removeFile(name string) {
	deleteUpload(KYCFolder, name, "kyc file")
}
