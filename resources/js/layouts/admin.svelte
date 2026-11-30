<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import ShieldIcon from "@lucide/svelte/icons/shield";
	import LayoutDashboardIcon from "@lucide/svelte/icons/layout-dashboard";
	import UsersIcon from "@lucide/svelte/icons/users";
	import Building2Icon from "@lucide/svelte/icons/building-2";
	import ScrollTextIcon from "@lucide/svelte/icons/scroll-text";
	import FileTextIcon from "@lucide/svelte/icons/file-text";
	import SettingsIcon from "@lucide/svelte/icons/settings";
	import ToggleRightIcon from "@lucide/svelte/icons/toggle-right";
	import LogOutIcon from "@lucide/svelte/icons/log-out";
	import AppShell from "@/components/app/app-shell.svelte";
	import FlashToasts from "@/components/app/flash-toasts.svelte";
	import PreferenceControls from "@/components/app/preference-controls.svelte";
	import UserMenu from "@/components/app/user-menu.svelte";

	let { children, auth, flash = {}, appName = "", features = {} } = $props();

	const brandName = $derived(appName || $t("app.brand"));

	const groups = $derived([
		{
			label: "admin.nav.overview",
			items: [{ href: "/admin/dashboard", label: "admin.nav.dashboard", icon: LayoutDashboardIcon }],
		},
		{
			label: "admin.nav.manage",
			items: [
				{ href: "/admin/users", label: "admin.nav.users", icon: UsersIcon },
				{ href: "/admin/teams", label: "admin.nav.teams", icon: Building2Icon },
			],
		},
		{
			label: "admin.nav.system",
			items: [
				{ href: "/admin/activity-logs", label: "admin.nav.activity_logs", icon: ScrollTextIcon },
				...(features.log_viewer !== false ? [{ href: "/admin/logs", label: "admin.nav.logs", icon: FileTextIcon }] : []),
				{ href: "/admin/settings", label: "admin.nav.settings", icon: SettingsIcon },
				{ href: "/admin/features", label: "admin.nav.features", icon: ToggleRightIcon },
			],
		},
	]);

	const menuItems = $derived([
		{ label: $t("app.account.logout"), icon: LogOutIcon, onSelect: () => router.post("/admin/logout") },
	]);
</script>

<FlashToasts {flash} />

<AppShell {groups}>
	{#snippet brand()}
		<a href="/admin/dashboard" class="flex min-w-0 items-center gap-2 rounded-md p-1 pr-2 hover:bg-muted">
			<span class="flex size-7 shrink-0 items-center justify-center rounded-md bg-primary text-primary-foreground">
				<ShieldIcon class="size-4" />
			</span>
			<span class="grid min-w-0 leading-tight">
				<span class="truncate text-sm font-semibold">{brandName}</span>
				<span class="truncate text-xs text-muted-foreground">{$t("admin.nav.badge")}</span>
			</span>
		</a>
	{/snippet}

	{#snippet userMenu()}
		<UserMenu name={auth.admin.name || auth.admin.email} email={auth.admin.email} icon={ShieldIcon} items={menuItems} />
	{/snippet}

	{#snippet actions()}
		<PreferenceControls />
	{/snippet}

	{@render children()}
</AppShell>
