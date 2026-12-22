package services

import (
	"errors"
	"fmt"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Applications are modules the admin offers and each team switches on for
// itself. An app works for a team while the admin offers it (the
// "apps.<key>" setting), the team's plan allows it (capability
// "app_<key>", D24) and the team switched it on (a team_apps row).
// Switching an app off, or withdrawing it, keeps its data.

const (
	AppNotes     = "notes"
	AppTasks     = "tasks"
	AppReminders = "reminders"
)

// ErrAppLimitReached: the team is at its plan's limit for the app's rows.
var ErrAppLimitReached = errors.New("apps.limit_reached")

// AppSpec describes one application.
type AppSpec struct {
	Key  string
	Icon string
	// Limit is the plan limit its rows count against (limits.<Limit>
	// without a plan).
	Limit    string
	Settings []SettingField
}

// Capability is what a plan grants or withholds.
func (a AppSpec) Capability() string {
	return AppCapability(a.Key)
}

// URL is the app's page in a team.
func (a AppSpec) URL(teamID uint) string {
	return fmt.Sprintf("/teams/%d/%s", teamID, a.Key)
}

// Apps is the registry, in display order.
var Apps = []AppSpec{
	{Key: AppNotes, Icon: "sticky-note", Limit: LimitNotes, Settings: []SettingField{
		{Key: "limits.notes", Kind: KindInt, Default: "200", Min: 1, Max: 100000},
	}},
	{Key: AppTasks, Icon: "check-square", Limit: LimitOpenTasks, Settings: []SettingField{
		// Done tasks do not count.
		{Key: "limits.open_tasks", Kind: KindInt, Default: "500", Min: 1, Max: 100000},
	}},
	{Key: AppReminders, Icon: "bell", Limit: LimitReminders, Settings: []SettingField{
		// Reminders still to be sent; finished ones do not count.
		{Key: "limits.reminders", Kind: KindInt, Default: "10", Min: 1, Max: 10000},
	}},
}

func init() {
	for _, app := range Apps {
		settingSpecs[AppSettingKey(app.Key)] = SettingField{Kind: KindBool, Group: "apps", Default: "true"}
		registerSettingFields("app:"+app.Key, app.Settings)
	}
}

// AppSpecOf returns a registered application.
func AppSpecOf(key string) (AppSpec, bool) {
	for _, app := range Apps {
		if app.Key == key {
			return app, true
		}
	}

	return AppSpec{}, false
}

// AppSettingKey is the settings row of the admin's switch.
func AppSettingKey(key string) string {
	return "apps." + key
}

// AppCapability is the capability key of an app.
func AppCapability(key string) string {
	return "app_" + key
}

// AppOffered reports whether the admin offers the app. ctx may be nil.
func AppOffered(ctx http.Context, key string) bool {
	return NewSettingsService().Bool(ctx, AppSettingKey(key))
}

// AvailableApps are the apps the team may switch on: offered and allowed by
// its plan.
func AvailableApps(ctx http.Context, team *models.Team) []AppSpec {
	var out []AppSpec
	for _, app := range Apps {
		if AppOffered(ctx, app.Key) && TeamAllows(ctx, team, app.Capability()) {
			out = append(out, app)
		}
	}

	return out
}

// SwitchedOnApps are the keys of the team's team_apps rows, whatever the
// admin and the plan say.
func SwitchedOnApps(team *models.Team) []string {
	var keys []string
	if team == nil {
		return keys
	}
	_ = facades.Orm().Query().Model(&models.TeamApp{}).Where("team_id", team.ID).Pluck("app", &keys)

	return keys
}

// EnabledApps are the apps working for the team now, in registry order.
func EnabledApps(ctx http.Context, team *models.Team) []AppSpec {
	on := map[string]bool{}
	for _, key := range SwitchedOnApps(team) {
		on[key] = true
	}
	var out []AppSpec
	for _, app := range AvailableApps(ctx, team) {
		if on[app.Key] {
			out = append(out, app)
		}
	}

	return out
}

// AppEnabled reports whether the app works for the team. ctx may be nil.
func AppEnabled(ctx http.Context, team *models.Team, key string) bool {
	if team == nil {
		return false
	}
	app, ok := AppSpecOf(key)
	if !ok || !AppOffered(ctx, key) || !TeamAllows(ctx, team, app.Capability()) {
		return false
	}
	exists, err := facades.Orm().Query().Model(&models.TeamApp{}).Where("team_id", team.ID).Where("app", key).Exists()

	return err == nil && exists
}

// EnableApp switches the app on for the team; false when it already was.
func EnableApp(team *models.Team, user *models.User, key string) (bool, error) {
	if switchedOn(team.ID, key) {
		return false, nil
	}
	row := models.TeamApp{TeamID: team.ID, App: key, EnabledBy: &user.ID}
	if err := facades.Orm().Query().Create(&row); err != nil {
		// Two managers clicking at once: the unique index keeps one row.
		if switchedOn(team.ID, key) {
			return false, nil
		}
		return false, fmt.Errorf("enable app %s: %w", key, err)
	}

	return true, nil
}

// DisableApp switches the app off for the team; false when it already was.
func DisableApp(team *models.Team, key string) (bool, error) {
	result, err := facades.Orm().Query().Where("team_id", team.ID).Where("app", key).Delete(&models.TeamApp{})
	if err != nil {
		return false, fmt.Errorf("disable app %s: %w", key, err)
	}

	return result.RowsAffected > 0, nil
}

func switchedOn(teamID uint, key string) bool {
	exists, err := facades.Orm().Query().Model(&models.TeamApp{}).Where("team_id", teamID).Where("app", key).Exists()

	return err == nil && exists
}

// TeamsUsingApp counts the teams that switched the app on (admin page).
func TeamsUsingApp(key string) int64 {
	count, _ := facades.Orm().Query().Model(&models.TeamApp{}).Where("app", key).Count()

	return count
}

// AppLimit is the team's cap on the app's rows.
func AppLimit(team *models.Team, key string) int {
	app, _ := AppSpecOf(key)

	return TeamLimit(team, app.Limit)
}

// lockTeamRow locks the team's row for the rest of the transaction, so two
// creates cannot both take the last slot under a limit.
func lockTeamRow(tx contractsorm.Query, teamID uint) error {
	var team models.Team
	if err := tx.Where("id", teamID).LockForUpdate().First(&team); err != nil {
		return fmt.Errorf("lock team %d: %w", teamID, err)
	}

	return nil
}

// rowExists tells a row deleted meanwhile from an update that changed
// nothing (MySQL reports 0 rows for both).
func rowExists(query contractsorm.Query, table string, id uint) bool {
	exists, err := query.Table(table).Where("id", id).Exists()

	return err != nil || exists
}

// DisplayNames maps user ids to their name, else their email (who wrote,
// edited or holds an app's rows).
func DisplayNames(ids []uint) map[uint]string {
	names := map[uint]string{}
	if len(ids) == 0 {
		return names
	}
	var users []models.User
	_ = facades.Orm().Query().WhereIn("id", toAny(ids)).Get(&users)
	for i := range users {
		names[users[i].ID] = displayName(&users[i])
	}

	return names
}
