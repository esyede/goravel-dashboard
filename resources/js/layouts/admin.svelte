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
	import ShieldIcon from "@lucide/svelte/icons/shield";
	import ChevronDownIcon from "@lucide/svelte/icons/chevron-down";
	import LayoutDashboardIcon from "@lucide/svelte/icons/layout-dashboard";
	import UsersIcon from "@lucide/svelte/icons/users";
	import ScrollTextIcon from "@lucide/svelte/icons/scroll-text";
	import FileTextIcon from "@lucide/svelte/icons/file-text";
	import MailIcon from "@lucide/svelte/icons/mail";
	import SettingsIcon from "@lucide/svelte/icons/settings";

	let { children, auth, flash = {}, appName = "" } = $props();

	// Toast each flash exactly once per response (M5-2, §9).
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

	const nav = [
		{ href: "/admin/dashboard", label: "admin.nav.dashboard", icon: LayoutDashboardIcon },
		{ href: "/admin/users", label: "admin.nav.users", icon: UsersIcon },
		{ href: "/admin/activity-logs", label: "admin.nav.activity_logs", icon: ScrollTextIcon },
		{ href: "/admin/logs", label: "admin.nav.logs", icon: FileTextIcon },
		{ href: "/admin/email-templates", label: "admin.nav.email_templates", icon: MailIcon },
		{ href: "/admin/settings", label: "admin.nav.settings", icon: SettingsIcon },
		{ href: "/admin/admins", label: "admin.nav.admins", icon: ShieldIcon },
	];

	const locales = [
		{ code: "en", label: "app.locale.en" },
		{ code: "id", label: "app.locale.id" },
	];

	function switchLocale(code) {
		window.location.href = `/locale/${code}`;
	}

	function logout() {
		router.post("/admin/logout");
	}
</script>

<ModeWatcher />
<Toaster />

<div class="flex min-h-screen bg-background text-foreground">
	<aside class="flex w-56 flex-col border-r">
		<div class="flex h-14 items-center gap-2 border-b px-4">
			<ShieldIcon class="size-4" />
			<a href="/admin/dashboard" class="font-semibold">{appName || $t("app.brand")}</a>
		</div>
		<nav class="flex-1 space-y-1 p-2">
			{#each nav as item (item.href)}
				<a
					href={item.href}
					class="flex items-center gap-2 rounded-md px-3 py-2 text-sm text-muted-foreground hover:bg-accent hover:text-accent-foreground"
				>
					<item.icon class="size-4" />
					{$t(item.label)}
				</a>
			{/each}
		</nav>
	</aside>

	<div class="flex flex-1 flex-col">
		<header class="border-b">
			<div class="flex h-14 items-center gap-3 px-4">
				<div class="flex-1"></div>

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
										<ShieldIcon class="size-4" />
									</Avatar.Fallback>
								</Avatar.Root>
								{auth.admin.name || auth.admin.email}
								<ChevronDownIcon />
							</Button>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end">
						<DropdownMenu.Label>{auth.admin.email}</DropdownMenu.Label>
						<DropdownMenu.Separator />
						<DropdownMenu.Item onclick={logout}>{$t("app.account.logout")}</DropdownMenu.Item>
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			</div>
		</header>

		<main class="mx-auto w-full max-w-6xl flex-1 px-4 py-8">
			{@render children()}
		</main>
	</div>
</div>
