package models

import (
	"github.com/goravel/framework/support/carbon"
)

// KYC statuses. A user without any submission is "none" (not a stored value).
const (
	KYCPending  = "pending"
	KYCApproved = "approved"
	KYCRejected = "rejected"
)

// KycSubmission is one identity verification request (see the migration).
type KycSubmission struct {
	ID              uint `gorm:"primaryKey"`
	UserID          uint
	Status          string
	DocumentFile    string
	DocumentMime    string
	SelfieFile      string
	SelfieMime      string
	RejectionReason *string
	ReviewedBy      *uint
	ReviewedAt      *carbon.DateTime
	CreatedAt       *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt       *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (KycSubmission) TableName() string {
	return "kyc_submissions"
}
