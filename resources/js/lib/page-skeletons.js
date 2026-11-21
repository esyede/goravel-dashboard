// Which skeleton shape fits each route. Used while a page visit is in flight
// (CSR): the target component chunk is still loading, so the skeleton is
// picked from the URL instead. Keep in sync with routes/web.go + routes/admin.go.
export function skeletonVariant(pathname) {
	if (pathname.endsWith("/dashboard")) return "dashboard";
	if (/\/(create|edit|general|profile|two-factor|onboarding)$/.test(pathname) || pathname.endsWith("/settings")) return "form";
	if (/\/\d+$/.test(pathname) || pathname.startsWith("/admin/logs/")) return "detail";
	if (/\/(projects|members|api|users|activity-logs|logs|notifications)$/.test(pathname)) return "table";
	return "generic";
}
