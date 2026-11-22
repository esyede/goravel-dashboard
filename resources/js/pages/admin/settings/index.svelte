<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Select from "@/components/ui/select";
	import * as Tabs from "@/components/ui/tabs";
	import { Switch } from "@/components/ui/switch";
	import PageHeader from "@/components/app/page-header.svelte";
	import Frame from "@/components/app/frame.svelte";
	import { hashTab } from "@/lib/hash-tab.svelte.js";
	import AppWindowIcon from "@lucide/svelte/icons/app-window";
	import DoorOpenIcon from "@lucide/svelte/icons/door-open";
	import WrenchIcon from "@lucide/svelte/icons/wrench";
	import ShieldCheckIcon from "@lucide/svelte/icons/shield-check";

	let { settings = {}, errors = {} } = $props();

	// svelte-ignore state_referenced_locally
	let name = $state(settings["app.name"]);
	// svelte-ignore state_referenced_locally
	let supportEmail = $state(settings["app.support_email"]);
	// svelte-ignore state_referenced_locally
	let defaultLocale = $state(settings["app.default_locale"]);
	// svelte-ignore state_referenced_locally
	let signupEnabled = $state(settings["auth.signup_enabled"] === "true");
	// svelte-ignore state_referenced_locally
	let maintenance = $state(settings["app.maintenance"] === "true");
	// svelte-ignore state_referenced_locally
	let twoFactorEnabled = $state(settings["security.two_factor_enabled"] === "true");
	// svelte-ignore state_referenced_locally
	let require2fa = $state(settings["security.require_admin_2fa"] === "true");
	let processing = $state(false);

	const tabs = [
		{ value: "app", label: "admin.settings.group_app", icon: AppWindowIcon },
		{ value: "access", label: "admin.settings.group_access", icon: DoorOpenIcon },
		{ value: "maintenance", label: "admin.settings.group_maintenance", icon: WrenchIcon },
		{ value: "security", label: "admin.settings.group_security", icon: ShieldCheckIcon },
	];
	const tab = hashTab(tabs.map((item) => item.value));

	// Validation errors only exist for the App fields: show that tab.
	$effect(() => {
		if (errors.name || errors.support_email || errors.default_locale) {
			tab.value = "app";
		}
	});

	function save(event) {
		event.preventDefault();
		router.patch(
			"/admin/settings",
			{
				name,
				support_email: supportEmail,
				default_locale: defaultLocale,
				signup_enabled: String(signupEnabled),
				maintenance: String(maintenance),
				two_factor_enabled: String(twoFactorEnabled),
				require_admin_2fa: String(require2fa),
			},
			{ preserveScroll: true, onStart: () => (processing = true), onFinish: () => (processing = false) },
		);
	}
</script>

{#snippet saveRow()}
	<div class="flex w-full items-center justify-between gap-3">
		<span class="text-xs text-muted-foreground">{$t("admin.settings.save_hint")}</span>
		<Button type="submit" size="sm" disabled={processing}>{$t("admin.settings.save")}</Button>
	</div>
{/snippet}

{#snippet toggleRow(id, label, hint, checked, onchange, disabled = false)}
	<div class="flex items-center justify-between gap-6 py-1">
		<div class="min-w-0">
			<Label for={id}>{$t(label)}</Label>
			<p class="mt-1 text-sm text-muted-foreground">{$t(hint)}</p>
		</div>
		<Switch {id} {checked} {disabled} onCheckedChange={onchange} />
	</div>
{/snippet}

<PageHeader title={$t("admin.settings.title")} description={$t("admin.settings.subtitle")} />

<form onsubmit={save}>
	<Tabs.Root bind:value={tab.value} class="gap-4">
		<Tabs.List variant="line" class="w-full justify-start gap-4 border-b px-0">
			{#each tabs as item (item.value)}
				{@const Icon = item.icon}
				<Tabs.Trigger value={item.value} class="flex-none px-1">
					<Icon />
					{$t(item.label)}
				</Tabs.Trigger>
			{/each}
		</Tabs.List>

		<Tabs.Content value="app">
			<Frame title={$t("admin.settings.group_app")} description={$t("admin.settings.group_app_desc")} footer={saveRow}>
				<div class="grid max-w-xl gap-5">
					<div class="grid gap-2">
						<Label for="name">{$t("admin.settings.field_name")}</Label>
						<Input id="name" name="name" bind:value={name} required aria-invalid={Boolean(errors.name)} />
						{#if errors.name}
							<p class="text-sm text-destructive">{$t(errors.name)}</p>
						{/if}
					</div>
					<div class="grid gap-2">
						<Label for="support_email">{$t("admin.settings.field_support_email")}</Label>
						<Input id="support_email" type="email" name="support_email" bind:value={supportEmail} aria-invalid={Boolean(errors.support_email)} />
						{#if errors.support_email}
							<p class="text-sm text-destructive">{$t(errors.support_email)}</p>
						{/if}
					</div>
					<div class="grid gap-2">
						<Label for="default_locale">{$t("admin.settings.field_default_locale")}</Label>
						<Select.Root type="single" value={defaultLocale} onValueChange={(value) => (defaultLocale = value)}>
							<Select.Trigger class="w-48" id="default_locale">{$t(`app.locale.${defaultLocale}`)}</Select.Trigger>
							<Select.Content>
								<Select.Item value="en">{$t("app.locale.en")}</Select.Item>
								<Select.Item value="id">{$t("app.locale.id")}</Select.Item>
							</Select.Content>
						</Select.Root>
						{#if errors.default_locale}
							<p class="text-sm text-destructive">{$t(errors.default_locale)}</p>
						{/if}
					</div>
				</div>
			</Frame>
		</Tabs.Content>

		<Tabs.Content value="access">
			<Frame title={$t("admin.settings.group_access")} description={$t("admin.settings.group_access_desc")} footer={saveRow}>
				<div class="max-w-xl">
					{@render toggleRow("signup_enabled", "admin.settings.field_signup_enabled", "admin.settings.field_signup_enabled_hint", signupEnabled, (v) => (signupEnabled = v))}
				</div>
			</Frame>
		</Tabs.Content>

		<Tabs.Content value="maintenance">
			<Frame title={$t("admin.settings.group_maintenance")} description={$t("admin.settings.group_maintenance_desc")} footer={saveRow}>
				<div class="max-w-xl">
					{@render toggleRow("maintenance", "admin.settings.field_maintenance", "admin.settings.field_maintenance_hint", maintenance, (v) => (maintenance = v))}
				</div>
			</Frame>
		</Tabs.Content>

		<Tabs.Content value="security">
			<Frame title={$t("admin.settings.group_security")} description={$t("admin.settings.group_security_desc")} footer={saveRow}>
				<div class="grid max-w-xl gap-4 divide-y [&>*+*]:pt-4">
					{@render toggleRow(
						"two_factor_enabled",
						"admin.settings.field_two_factor_enabled",
						"admin.settings.field_two_factor_enabled_hint",
						twoFactorEnabled,
						(v) => {
							twoFactorEnabled = v;
							// Requiring 2FA is meaningless while the feature is off.
							if (!v) require2fa = false;
						},
					)}
					{@render toggleRow(
						"require_admin_2fa",
						"admin.settings.field_require_admin_2fa",
						"admin.settings.field_require_admin_2fa_hint",
						require2fa,
						(v) => (require2fa = v),
						!twoFactorEnabled,
					)}
					{#if twoFactorEnabled}
						<div class="flex items-center justify-between gap-4">
							<p class="text-sm text-muted-foreground">{$t("admin.settings.two_factor_manage_hint")}</p>
							<Button href="/admin/settings/two-factor" variant="outline" size="sm">{$t("admin.settings.two_factor_manage")}</Button>
						</div>
					{/if}
				</div>
			</Frame>
		</Tabs.Content>
	</Tabs.Root>
</form>
