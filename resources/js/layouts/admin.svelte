<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import * as Avatar from "@/components/ui/avatar";
	import ShieldIcon from "@lucide/svelte/icons/shield";
	import LayoutDashboardIcon from "@lucide/svelte/icons/layout-dashboard";
	import UsersIcon from "@lucide/svelte/icons/users";
	import ScrollTextIcon from "@lucide/svelte/icons/scroll-text";
	import FileTextIcon from "@lucide/svelte/icons/file-text";
	import SettingsIcon from "@lucide/svelte/icons/settings";
	import LogOutIcon from "@lucide/svelte/icons/log-out";
	import AppShell from "@/components/app/app-shell.svelte";
	import FlashToasts from "@/components/app/flash-toasts.svelte";
	import PreferenceControls from "@/components/app/preference-controls.svelte";

	let { children, auth, flash = {}, appName = "" } = $props();

	const groups = [
		{
			label: "admin.nav.section",
			items: [
				{ href: "/admin/dashboard", label: "admin.nav.dashboard", icon: LayoutDashboardIcon },
				{ href: "/admin/users", label: "admin.nav.users", icon: UsersIcon },
				{ href: "/admin/activity-logs", label: "admin.nav.activity_logs", icon: ScrollTextIcon },
				{ href: "/admin/logs", label: "admin.nav.logs", icon: FileTextIcon },
				{ href: "/admin/settings", label: "admin.nav.settings", icon: SettingsIcon },
			],
		},
	];

	function logout() {
		router.post("/admin/logout");
	}
</script>

<FlashToasts {flash} />

<AppShell {appName} brandHref="/admin/dashboard" {groups}>
	{#snippet sidebarTop()}
		<div class="flex items-center gap-2 rounded-lg border bg-background px-3 py-2.5 text-sm font-medium">
			<ShieldIcon class="size-4 text-primary" />
			{$t("admin.nav.badge")}
		</div>
	{/snippet}

	{#snippet actions()}
		<PreferenceControls />

		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button variant="ghost" class="ml-1 gap-2 px-1.5" {...props}>
						<Avatar.Root class="size-7">
							<Avatar.Fallback class="bg-primary/10 text-primary">
								<ShieldIcon class="size-4" />
							</Avatar.Fallback>
						</Avatar.Root>
						<span class="hidden max-w-40 truncate sm:inline">{auth.admin.name || auth.admin.email}</span>
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end" class="w-56">
				<DropdownMenu.Label class="font-normal">
					<p class="truncate text-sm font-medium">{auth.admin.name || auth.admin.email}</p>
					{#if auth.admin.name}
						<p class="truncate text-xs text-muted-foreground">{auth.admin.email}</p>
					{/if}
				</DropdownMenu.Label>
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
