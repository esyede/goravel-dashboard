package database

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"

	"goravel/database/migrations"
	"goravel/database/seeders"
)

type Kernel struct {
}

func (kernel Kernel) Migrations() []schema.Migration {
	return []schema.Migration{
		&migrations.M20210101000001CreateUsersTable{},
		&migrations.M20210101000002CreateJobsTable{},
		&migrations.M20210101000003CreateAuthTokensTable{},
		&migrations.M20210101000004CreateTeamsTable{},
		&migrations.M20210101000005CreateTeamUserTable{},
		&migrations.M20210101000006CreateTeamInvitationsTable{},
		&migrations.M20210101000007CreateProjectsTable{},
		&migrations.M20210101000008CreateAdminsTable{},
		&migrations.M20210101000009CreateAdminAuthTokensTable{},
		&migrations.M20210101000010CreateActivityLogsTable{},
		&migrations.M20210101000011CreateSettingsTable{},
		&migrations.M20210101000014CreateNotificationsTable{},
		&migrations.M20210101000015CreateApiTokensTable{},
		&migrations.M20210101000016AddTotpLastStepColumns{},
		&migrations.M20210101000017DropEmailTemplatesTable{},
		&migrations.M20210101000018CreateKycSubmissionsTable{},
		&migrations.M20210101000019DropProjectsTable{},
		&migrations.M20210101000020CreateUserDevicesTable{},
		&migrations.M20210101000021AddQueryIndexes{},
		&migrations.M20210101000022CreateBannersTable{},
		&migrations.M20210101000023CreateNewsTable{},
		&migrations.M20210101000024AddNewsNotifiedAt{},
		&migrations.M20210101000025CreateBillingTables{},
		&migrations.M20210101000026CreatePaymentChannelsTable{},
		&migrations.M20210101000027AddNewsFormat{},
		&migrations.M20210101000028AddActivityTeamIndexes{},
		&migrations.M20210101000029AddUsersTrialUsedAt{},
		&migrations.M20210101000030CreatePasskeysTable{},
		&migrations.M20210101000031AddLookupIndexes{},
		&migrations.M20210101000032CreateLocksTable{},
		&migrations.M20210101000033AddActivityCategory{},
		&migrations.M20210101000034AddNewsNotifyProgress{},
		&migrations.M20210101000035AddSubscriptionUpdatedIndex{},
		&migrations.M20210101000036AddUserTimezone{},
		&migrations.M20210101000037CreateMailSuppressionsTable{},
		&migrations.M20210101000038AddNameToAuthTokens{},
		&migrations.M20210101000039LetMembersJoinManyTeams{},
		&migrations.M20210101000040CreatePaymentEventsTable{},
		&migrations.M20210101000041AddInvoicesGatewayCheckedAt{},
		&migrations.M20210101000042CreateAdminAlertsTable{},
		&migrations.M20210101000043CreateMailLogsTable{},
		&migrations.M20210101000044CreateAdminMcpTokensTable{},
		&migrations.M20210101000045IndexInvoicesForReconcile{},
		&migrations.M20210101000046AddAccessRoleToAdmins{},
		&migrations.M20210101000047CreateBackupHealthTable{},
		&migrations.M20210101000048TrackPendingGatewayPayment{},
		&migrations.M20210101000049CreateBillingMailOutbox{},
		&migrations.M20210101000050CreatePaymentAttempts{},
		&migrations.M20210101000051KeepInvoicesOfDeletedTeams{},
		&migrations.M20210101000052AddSqlAccessToAdminMcpTokens{},
		&migrations.M20210101000053CreateTeamAppsTable{},
		&migrations.M20210101000054CreateNotesTable{},
		&migrations.M20210101000055CreateTasksTable{},
		&migrations.M20210101000056CreateRemindersTable{},
	}
}

func (kernel Kernel) Seeders() []seeder.Seeder {
	return []seeder.Seeder{
		&seeders.DatabaseSeeder{},
	}
}
