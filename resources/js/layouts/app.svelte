<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { ModeWatcher, toggleMode, mode } from "mode-watcher";
	import { Button } from "@/components/ui/button";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import * as Avatar from "@/components/ui/avatar";
	import { Toaster } from "@/components/ui/sonner";
	import { toast } from "svelte-sonner";
	import MoonIcon from "@lucide/svelte/icons/moon";
	import SunIcon from "@lucide/svelte/icons/sun";
	import UserIcon from "@lucide/svelte/icons/user";
	import ChevronDownIcon from "@lucide/svelte/icons/chevron-down";
	import PlusIcon from "@lucide/svelte/icons/plus";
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

	// Toast each flash exactly once per response (M5-2).
	let lastFlash = $state(undefined);
	$effect(() => {
		if (flash === lastFlash || (!flash.success && !flash.error)) {
			return;
		}
		lastFlash = flash;
		if (flash.success) {
			toast.success($t(flash.success));
		} else {
			toast.error($t(flash.error));
		}
	});

	// One team per user (D3): the header shows that team, not a switcher.
	const team = $derived(currentTeam ?? auth.teams[0] ?? null);
	const canManageSettings = $derived(
		currentTeam ? currentTeam.isOwner || currentTeam.permissions.manage_settings : Boolean(team?.isOwner),
	);

	const locales = [
		{ code: "en", label: "app.locale.en" },
		{ code: "id", label: "app.locale.id" },
	];

	function switchLocale(code) {
		window.location.href = `/locale/${code}`;
	}

	function logout() {
		router.post("/logout");
	}
</script>

<ModeWatcher />
<Toaster />

{#if impersonation}
	<ImpersonationBanner {auth} {impersonation} />
{/if}

<div class="min-h-screen bg-background text-foreground">
	<header class="border-b">
		<div class="mx-auto flex h-14 max-w-6xl items-center gap-3 px-4">
			<a href="/dashboard" class="font-semibold">{appName || $t("app.brand")}</a>

			{#if team}
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Button variant="ghost" size="sm" {...props}>
								{team.name}
								<ChevronDownIcon />
							</Button>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content>
						<DropdownMenu.Label>{$t("app.nav.teams")}</DropdownMenu.Label>
						<DropdownMenu.Item onclick={() => router.visit(`/teams/${team.id}/dashboard`)}>
							{$t("app.nav.dashboard")}
						</DropdownMenu.Item>
						<DropdownMenu.Item onclick={() => router.visit(`/teams/${team.id}/projects`)}>
							{$t("app.nav.projects")}
						</DropdownMenu.Item>
						<DropdownMenu.Item onclick={() => router.visit(`/teams/${team.id}/settings/members`)}>
							{$t("app.nav.members")}
						</DropdownMenu.Item>
						<DropdownMenu.Item onclick={() => router.visit(`/teams/${team.id}/settings/general`)}>
							{$t("app.nav.settings")}
						</DropdownMenu.Item>
						{#if canManageSettings}
							<DropdownMenu.Item onclick={() => router.visit(`/teams/${team.id}/settings/api`)}>
								{$t("app.nav.api")}
							</DropdownMenu.Item>
						{/if}
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			{:else}
				<Button variant="ghost" size="sm" href="/teams/create">
					<PlusIcon />
					{$t("app.nav.create_team")}
				</Button>
			{/if}

			<div class="flex-1"></div>

			<NotificationBell {notifications} />

			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button variant="ghost" size="sm" {...props}>
							{$t("app.locale.label")}
							<ChevronDownIcon />
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end">
					{#each locales as item (item.code)}
						<DropdownMenu.Item onclick={() => switchLocale(item.code)}>
							{$t(item.label)}
						</DropdownMenu.Item>
					{/each}
				</DropdownMenu.Content>
			</DropdownMenu.Root>

			<Button variant="ghost" size="icon" onclick={toggleMode} aria-label={$t("app.theme.toggle")}>
				{#if mode.current === "light"}
					<MoonIcon />
				{:else}
					<SunIcon />
				{/if}
			</Button>

			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button variant="ghost" size="sm" {...props}>
							<Avatar.Root class="size-6">
								<Avatar.Fallback>
									<UserIcon class="size-4" />
								</Avatar.Fallback>
							</Avatar.Root>
							{auth.user.name || auth.user.email}
							<ChevronDownIcon />
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end">
					<DropdownMenu.Label>{auth.user.email}</DropdownMenu.Label>
					<DropdownMenu.Separator />
					<DropdownMenu.Item onclick={() => router.visit("/settings/profile")}>
						{$t("app.account.profile")}
					</DropdownMenu.Item>
					<DropdownMenu.Item onclick={() => router.visit("/notifications")}>
						{$t("app.account.notifications")}
					</DropdownMenu.Item>
					<DropdownMenu.Item onclick={logout}>{$t("app.account.logout")}</DropdownMenu.Item>
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		</div>
	</header>

	<main class="mx-auto max-w-6xl px-4 py-8">
		{@render children()}
	</main>

	<footer class="flex justify-center gap-4 border-t py-4 text-sm text-muted-foreground">
		<a href="/terms" class="hover:underline">{$t("app.footer.terms")}</a>
		<a href="/privacy" class="hover:underline">{$t("app.footer.privacy")}</a>
	</footer>
</div>
