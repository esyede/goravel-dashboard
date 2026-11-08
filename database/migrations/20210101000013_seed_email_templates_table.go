package migrations

import (
	"fmt"

	"github.com/goravel/framework/facades"

	"goravel/app/services"
)

type M20210101000013SeedEmailTemplatesTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000013SeedEmailTemplatesTable) Signature() string {
	return "20210101000013_seed_email_templates_table"
}

// Up seeds the file defaults so every key × locale exists as a row (M10-1).
// It runs as its own migration: inside the table-create transaction the seeding
// connection cannot see the uncommitted table.
func (r *M20210101000013SeedEmailTemplatesTable) Up() error {
	for _, key := range services.TemplateKeys {
		for _, locale := range []string{"en", "id"} {
			subject, body, err := services.ReadTemplateFile(key, locale)
			if err != nil {
				return err
			}

			if _, err := facades.Orm().Query().Exec(
				"INSERT INTO email_templates (key, locale, subject, body_html, is_customized, created_at, updated_at) VALUES (?, ?, ?, ?, false, now(), now()) ON CONFLICT (key, locale) DO NOTHING",
				key, locale, subject, body,
			); err != nil {
				return fmt.Errorf("seed email template %s.%s: %w", key, locale, err)
			}
		}
	}

	return nil
}

// Down Reverse the migrations.
func (r *M20210101000013SeedEmailTemplatesTable) Down() error {
	_, err := facades.Orm().Query().Exec("DELETE FROM email_templates")

	return err
}
