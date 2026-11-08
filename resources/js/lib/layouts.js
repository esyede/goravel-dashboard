import adminLayout from "@/layouts/admin.svelte";
import appLayout from "@/layouts/app.svelte";
import guestLayout from "@/layouts/guest.svelte";
import shellLayout from "@/layouts/shell.svelte";

const guestPages = ["auth/", "invitations/", "legal/", "welcome"];

export function resolveLayout(name) {
	if (name.startsWith("errors/")) {
		return shellLayout;
	}

	if (name === "admin/login") {
		return guestLayout;
	}

	if (name.startsWith("admin/")) {
		return adminLayout;
	}

	if (guestPages.some((prefix) => name.startsWith(prefix))) {
		return guestLayout;
	}

	return appLayout;
}
