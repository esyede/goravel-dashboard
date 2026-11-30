<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import LayoutDashboardIcon from "@lucide/svelte/icons/layout-dashboard";
	import FolderKanbanIcon from "@lucide/svelte/icons/folder-kanban";
	import UsersIcon from "@lucide/svelte/icons/users";
	import SettingsIcon from "@lucide/svelte/icons/settings";
	import KeyRoundIcon from "@lucide/svelte/icons/key-round";
	import PlusIcon from "@lucide/svelte/icons/plus";
	import UserIcon from "@lucide/svelte/icons/user";
	import BellIcon from "@lucide/svelte/icons/bell";
	import LogOutIcon from "@lucide/svelte/icons/log-out";
	import ShieldIcon from "@lucide/svelte/icons/shield";
	import FileTextIcon from "@lucide/svelte/icons/file-text";
	import ScrollTextIcon from "@lucide/svelte/icons/scroll-text";
	import AppShell from "@/components/app/app-shell.svelte";
	import FlashToasts from "@/components/app/flash-toasts.svelte";
	import PreferenceControls from "@/components/app/preference-controls.svelte";
	import ImpersonationBanner from "@/components/app/impersonation-banner.svelte";
	import NotificationBell from "@/components/app/notification-bell.svelte";
	import UserMenu from "@/components/app/user-menu.svelte";

	let {
		children,
		auth,
		currentTeam,
		impersonation = null,
		flash = {},
		appName = "",
		features = { twoFactor: false },
		notifications = { unread: 0, latest: [] },
	} = $props();

	// One team per user (D3): the sidebar shows that team, not a switcher.
	const team = $derived(currentTeam ?? auth.teams[0] ?? null);
	const role = $derived(currentTeam?.role ?? (team?.isOwner ? "owner" : null));
	const canManageSettings = $derived(
		currentTeam ? currentTeam.isOwner || currentTeam.permissions.manage_settings : Boolean(team?.isOwner),
	);
	const brandName = $derived(appName || $t("app.brand"));

	const displayName = $derived(auth.user.name || auth.user.email);
	const initials = $derived(
		displayName
			.split(/[\s@.]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((part) => part[0].toUpperCase())
			.join(""),
	);

	const groups = $derived([
		{
			label: "app.nav.workspace",
			items: team
				? [
						{ href: `/teams/${team.id}/dashboard`, label: "app.nav.dashboard", icon: LayoutDashboardIcon },
						...(features.projects !== false
							? [{ href: `/htmx/teams/${team.id}/projects`, label: "app.nav.projects", icon: FolderKanbanIcon }]
							: []),
					]
				: [{ href: "/teams/create", label: "app.nav.create_team", icon: PlusIcon }],
		},
		{
			label: "app.nav.team_group",
			items: team
				? [
						{ href: `/teams/${team.id}/settings/members`, label: "app.nav.members", icon: UsersIcon },
						{ href: `/teams/${team.id}/settings/general`, label: "app.nav.settings", icon: SettingsIcon },
						...(canManageSettings && features.api !== false
							? [{ href: `/teams/${team.id}/settings/api`, label: "app.nav.api", icon: KeyRoundIcon }]
							: []),
					]
				: [],
		},
		{
			label: "app.account.label",
			items: [
				{ href: "/settings/profile", match: "/settings/profile", label: "app.account.profile", icon: UserIcon },
				...(features.twoFactor
					? [{ href: "/settings/two-factor", label: "app.account.security", icon: ShieldIcon }]
					: []),
				...(features.notifications !== false
					? [
							{
								href: "/notifications",
								label: "app.account.notifications",
								icon: BellIcon,
								badge: notifications.unread > 0 ? notifications.unread : null,
							},
						]
					: []),
			],
		},
	]);

	const menuItems = $derived([
		{ label: $t("app.account.profile"), icon: UserIcon, onSelect: () => router.visit("/settings/profile") },
		{ label: $t("app.footer.terms"), icon: FileTextIcon, onSelect: () => router.visit("/terms") },
		{ label: $t("app.footer.privacy"), icon: ScrollTextIcon, onSelect: () => router.visit("/privacy") },
		{ label: $t("app.account.logout"), icon: LogOutIcon, onSelect: () => router.post("/logout"), separatorBefore: true },
	]);
</script>

<FlashToasts {flash} />

<AppShell {groups}>
	{#snippet banner()}
		{#if impersonation}
			<ImpersonationBanner {auth} {impersonation} />
		{/if}
	{/snippet}

	{#snippet brand()}
		<a href={team ? `/teams/${team.id}/dashboard` : "/dashboard"} class="flex min-w-0 items-center gap-2 rounded-md p-1 pr-2 hover:bg-muted">
			<span class="flex size-7 shrink-0 items-center justify-center rounded-md bg-primary text-xs font-bold text-primary-foreground">
				{(team?.name ?? brandName).charAt(0).toUpperCase()}
			</span>
			<span class="grid min-w-0 leading-tight">
				<span class="truncate text-sm font-semibold">{team?.name ?? brandName}</span>
				<span class="truncate text-xs text-muted-foreground">{role ? $t(`team.roles.${role}`) : brandName}</span>
			</span>
		</a>
	{/snippet}

	{#snippet userMenu()}
		<UserMenu name={displayName} email={auth.user.email} {initials} items={menuItems} />
	{/snippet}

	{#snippet actions()}
		{#if features.notifications !== false}
			<NotificationBell {notifications} />
		{/if}
		<PreferenceControls />
	{/snippet}

	{@render children()}
</AppShell>
