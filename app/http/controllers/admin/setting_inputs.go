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
		if field.Hidden {
			continue
		}
		input := views.SettingInput{
			Key: field.Key, Name: views.SettingFormName(field.Key), Kind: field.Kind,
			Min: field.Min, Max: field.Max, Email: field.Email, Label: field.Label, Help: field.Help,
		}
		input.Env = settings.FromEnv(field.Key)
		switch {
		case field.Kind == services.KindSecret:
			input.Hint = settings.SecretHint(ctx, field.Key)
		case posted != nil:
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

// readSettingInputs collects the posted values. A field left out of the
// request keeps its stored value; an
// empty secret keeps the stored one and its "remove" box clears it; a
// missing bool is false (unchecked boxes are not posted). Hidden fields
// are written by code only, never from a form.
func readSettingInputs(ctx http.Context, fields []services.SettingField) map[string]string {
	values := map[string]string{}
	posted := ctx.Request().All()
	for _, field := range fields {
		if field.Hidden {
			continue
		}
		name := views.SettingFormName(field.Key)
		_, sent := posted[name]
		if !sent && field.Kind != services.KindBool && posted[name+"__clear"] == nil {
			continue
		}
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
