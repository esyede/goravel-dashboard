package admin

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/views"
)

// settingInputs builds the form fields of a feature modal or a System card.
// posted (nil on first show) refills non-secret values after a 422; errs
// maps setting keys to error lang keys.
func settingInputs(ctx http.Context, p *views.Page, fields []services.SettingField, posted, errs map[string]string) []views.SettingInput {
	settings := services.NewSettingsService()
	out := make([]views.SettingInput, 0, len(fields))
	for _, field := range fields {
		input := views.SettingInput{
			Key: field.Key, Name: views.SettingFormName(field.Key), Kind: field.Kind,
			Min: field.Min, Max: field.Max, Email: field.Email,
		}
		if field.Env != "" {
			if _, set := services.EnvOverride(field.Env); set {
				input.Env = field.Env
			}
		}
		switch {
		case field.Kind == services.KindSecret:
			input.Hint = settings.SecretHint(ctx, field.Key)
		case posted != nil && input.Env == "":
			input.Value = posted[field.Key]
		default:
			input.Value = settings.String(ctx, field.Key)
		}
		for _, option := range field.Options {
			input.Options = append(input.Options, views.Option{Value: option, Label: p.T("ui.settings_fields." + strings.ReplaceAll(field.Key, ".", "_") + ".options." + option)})
		}
		if message, ok := errs[field.Key]; ok {
			input.Err = settingErrorText(p, field, message)
		}
		out = append(out, input)
	}

	return out
}

// settingErrorText turns an Update error into the message shown under the
// field (a range error names the field's bounds).
func settingErrorText(p *views.Page, field services.SettingField, message string) string {
	if message == services.SettingErrorRange {
		return p.Tf(message, map[string]string{"min": strconv.Itoa(field.Min), "max": strconv.Itoa(field.Max)})
	}

	return p.T(message)
}

// readSettingInputs collects the posted values of fields not locked by the
// environment. An empty secret keeps the stored one; its "remove" box
// clears it. A missing bool is false (unchecked boxes are not posted).
func readSettingInputs(ctx http.Context, fields []services.SettingField) map[string]string {
	values := map[string]string{}
	for _, field := range fields {
		if field.Env != "" {
			if _, set := services.EnvOverride(field.Env); set {
				continue
			}
		}
		name := views.SettingFormName(field.Key)
		value := ctx.Request().Input(name)
		switch field.Kind {
		case services.KindSecret:
			if ctx.Request().Input(name+"__clear") == "1" {
				value = services.ClearSecret
			}
		case services.KindBool:
			if value != "true" {
				value = "false"
			}
		}
		values[field.Key] = value
	}

	return values
}

// changedSettingKeys lists the keys whose value is new, for the activity
// log (never the values: some are secrets).
func changedSettingKeys(ctx http.Context, values map[string]string) []string {
	settings := services.NewSettingsService()
	keys := []string{}
	for key, value := range values {
		field, _ := services.SettingSpec(key)
		if field.Kind == services.KindSecret {
			if value != "" {
				keys = append(keys, key)
			}
			continue
		}
		if strings.TrimSpace(value) != settings.String(ctx, key) {
			keys = append(keys, key)
		}
	}

	return keys
}
