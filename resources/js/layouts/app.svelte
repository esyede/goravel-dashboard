<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import * as Avatar from "@/components/ui/avatar";
	import LayoutDashboardIcon from "@lucide/svelte/icons/layout-dashboard";
	import FolderKanbanIcon from "@lucide/svelte/icons/folder-kanban";
	import UsersIcon from "@lucide/svelte/icons/users";
	import SettingsIcon from "@lucide/svelte/icons/settings";
	import KeyRoundIcon from "@lucide/svelte/icons/key-round";
	import PlusIcon from "@lucide/svelte/icons/plus";
	import UserIcon from "@lucide/svelte/icons/user";
	import BellIcon from "@lucide/svelte/icons/bell";
	import LogOutIcon from "@lucide/svelte/icons/log-out";
	import AppShell from "@/components/app/app-shell.svelte";
	import FlashToasts from "@/components/app/flash-toasts.svelte";
	import PreferenceControls from "@/components/app/preference-controls.svelte";
	import ImpersonationBanner from "@/components/app/impersonation-banner.svelte";
	import NotificationBell from "@/components/app/notification-bell.svelte";

	let {
		children,
		auth,
		currentTeam,
		impersonation = null,
		flash = {},
		appName = "",
		notifications = { unread: 0, latest: [] },
	} = $props();

	// One team per user (D3): the sidebar shows that team, not a switcher.
	const team = $derived(currentTeam ?? auth.teams[0] ?? null);
	const role = $derived(currentTeam?.role ?? (team?.isOwner ? "owner" : null));
	const canManageSettings = $derived(
		currentTeam ? currentTeam.isOwner || currentTeam.permissions.manage_settings : Boolean(team?.isOwner),
	);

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
						{ href: `/teams/${team.id}/projects`, label: "app.nav.projects", icon: FolderKanbanIcon },
						{ href: `/teams/${team.id}/settings/members`, label: "app.nav.members", icon: UsersIcon },
						{ href: `/teams/${team.id}/settings/general`, label: "app.nav.settings", icon: SettingsIcon },
						...(canManageSettings
							? [{ href: `/teams/${team.id}/settings/api`, label: "app.nav.api", icon: KeyRoundIcon }]
							: []),
					]
				: [{ href: "/teams/create", label: "app.nav.create_team", icon: PlusIcon }],
		},
		{
			label: "app.account.label",
			items: [
				{ href: "/settings/profile", match: "/settings", label: "app.account.profile", icon: UserIcon },
				{
					href: "/notifications",
					label: "app.account.notifications",
					icon: BellIcon,
					badge: notifications.unread > 0 ? notifications.unread : null,
				},
			],
		},
	]);

	function logout() {
		router.post("/logout");
	}
</script>

<FlashToasts {flash} />

<AppShell {appName} {groups}>
	{#snippet banner()}
		{#if impersonation}
			<ImpersonationBanner {auth} {impersonation} />
		{/if}
	{/snippet}

	{#snippet sidebarTop()}
		{#if team}
			<div class="rounded-lg border bg-background px-3 py-2.5">
				<p class="truncate text-sm font-medium">{team.name}</p>
				{#if role}
					<p class="text-xs text-muted-foreground">{$t(`team.roles.${role}`)}</p>
				{/if}
			</div>
		{/if}
	{/snippet}

	{#snippet sidebarFooter()}
		<div class="flex gap-4 px-3 text-xs text-muted-foreground">
			<a href="/terms" class="hover:text-foreground">{$t("app.footer.terms")}</a>
			<a href="/privacy" class="hover:text-foreground">{$t("app.footer.privacy")}</a>
		</div>
	{/snippet}

	{#snippet actions()}
		<NotificationBell {notifications} />
		<PreferenceControls />

		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button variant="ghost" class="ml-1 gap-2 px-1.5" {...props}>
						<Avatar.Root class="size-7">
							<Avatar.Fallback class="bg-primary/10 text-xs font-medium text-primary">
								{initials || "?"}
							</Avatar.Fallback>
						</Avatar.Root>
						<span class="hidden max-w-40 truncate sm:inline">{displayName}</span>
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end" class="w-56">
				<DropdownMenu.Label class="font-normal">
					<p class="truncate text-sm font-medium">{auth.user.name || auth.user.email}</p>
					{#if auth.user.name}
						<p class="truncate text-xs text-muted-foreground">{auth.user.email}</p>
					{/if}
				</DropdownMenu.Label>
				<DropdownMenu.Separator />
				<DropdownMenu.Item onclick={() => router.visit("/settings/profile")}>
					<UserIcon />
					{$t("app.account.profile")}
				</DropdownMenu.Item>
				<DropdownMenu.Item onclick={() => router.visit("/notifications")}>
					<BellIcon />
					{$t("app.account.notifications")}
				</DropdownMenu.Item>
				<DropdownMenu.Separator />
				<DropdownMenu.Item onclick={logout}>
					<LogOutIcon />
					{$t("app.account.logout")}
				</DropdownMenu.Item>
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{/snippet}

	{@render children()}
</AppShell>
