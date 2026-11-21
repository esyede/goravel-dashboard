// activityLabel turns an audit action ("project.create") into a readable verb
// phrase from the `activity` i18n namespace, falling back to the raw action
// for rows written by features that no longer exist.
export function activityLabel(t, action) {
	return t(`activity.${action}`, { default: action });
}
