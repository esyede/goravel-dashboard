package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000018CreateKycSubmissionsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000018CreateKycSubmissionsTable) Signature() string {
	return "20210101000018_create_kyc_submissions_table"
}

// Up creates kyc_submissions: one row per identity verification request (a
// photo of the KTP and a selfie holding it).
// A user's newest row is their KYC status; older rows are the history of
// rejected attempts. Document and selfie files live encrypted on disk
// (storage/app/kyc); the row only keeps their file names.
func (r *M20210101000018CreateKycSubmissionsTable) Up() error {
	return facades.Schema().Create("kyc_submissions", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("user_id")
		table.String("status", 20) // pending | approved | rejected
		table.String("document_file")
		table.String("document_mime", 50)
		table.String("selfie_file")
		table.String("selfie_mime", 50)
		table.Text("rejection_reason").Nullable()
		table.UnsignedBigInteger("reviewed_by").Nullable()
		table.Timestamp("reviewed_at").Nullable()
		table.Timestamps()
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
		table.Index("user_id")
		table.Index("status")
	})
}

// Down Reverse the migrations.
func (r *M20210101000018CreateKycSubmissionsTable) Down() error {
	return facades.Schema().DropIfExists("kyc_submissions")
}
