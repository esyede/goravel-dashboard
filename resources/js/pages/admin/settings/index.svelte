<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Card from "@/components/ui/card";
	import * as Select from "@/components/ui/select";
	import { Switch } from "@/components/ui/switch";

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
	const twoFactorManage = `/admin/settings/two-factor`;

	function save(event) {
		event.preventDefault();
		router.patch("/admin/settings", {
			name,
			support_email: supportEmail,
			default_locale: defaultLocale,
			signup_enabled: String(signupEnabled),
			maintenance: String(maintenance),
			two_factor_enabled: String(twoFactorEnabled),
			require_admin_2fa: String(require2fa),
		});
	}
</script>

<div>
	<h1 class="text-2xl font-semibold">{$t("admin.settings.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("admin.settings.subtitle")}</p>
</div>

<form onsubmit={save}>
	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("admin.settings.group_app")}</Card.Title>
		</Card.Header>
		<Card.Content class="grid gap-4 sm:max-w-md">
			<div class="grid gap-2">
				<Label for="name">{$t("admin.settings.field_name")}</Label>
				<Input id="name" name="name" bind:value={name} required />
				{#if errors.name}
					<p class="text-sm text-destructive">{$t(errors.name)}</p>
				{/if}
			</div>
			<div class="grid gap-2">
				<Label for="support_email">{$t("admin.settings.field_support_email")}</Label>
				<Input id="support_email" type="email" name="support_email" bind:value={supportEmail} />
				{#if errors.support_email}
					<p class="text-sm text-destructive">{$t(errors.support_email)}</p>
				{/if}
			</div>
			<div class="grid gap-2">
				<Label for="default_locale">{$t("admin.settings.field_default_locale")}</Label>
				<Select.Root type="single" value={defaultLocale} onValueChange={(value) => (defaultLocale = value)}>
					<Select.Trigger class="w-40" id="default_locale">
						{$t(`app.locale.${defaultLocale}`)}
					</Select.Trigger>
					<Select.Content>
						<Select.Item value="en">{$t("app.locale.en")}</Select.Item>
						<Select.Item value="id">{$t("app.locale.id")}</Select.Item>
					</Select.Content>
				</Select.Root>
				{#if errors.default_locale}
					<p class="text-sm text-destructive">{$t(errors.default_locale)}</p>
				{/if}
			</div>
		</Card.Content>
	</Card.Root>

	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("admin.settings.group_access")}</Card.Title>
		</Card.Header>
		<Card.Content>
			<div class="flex items-center justify-between gap-4 sm:max-w-md">
				<div>
					<Label for="signup_enabled">{$t("admin.settings.field_signup_enabled")}</Label>
					<p class="text-sm text-muted-foreground">{$t("admin.settings.field_signup_enabled_hint")}</p>
				</div>
				<Switch id="signup_enabled" bind:checked={signupEnabled} />
			</div>
		</Card.Content>
	</Card.Root>

	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("admin.settings.group_maintenance")}</Card.Title>
		</Card.Header>
		<Card.Content>
			<div class="flex items-center justify-between gap-4 sm:max-w-md">
				<div>
					<Label for="maintenance">{$t("admin.settings.field_maintenance")}</Label>
					<p class="text-sm text-muted-foreground">{$t("admin.settings.field_maintenance_hint")}</p>
				</div>
				<Switch id="maintenance" bind:checked={maintenance} />
			</div>
		</Card.Content>
	</Card.Root>

	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("admin.settings.group_security")}</Card.Title>
		</Card.Header>
		<Card.Content class="space-y-6">
			<div class="flex items-center justify-between gap-4 sm:max-w-md">
				<div>
					<Label for="two_factor_enabled">{$t("admin.settings.field_two_factor_enabled")}</Label>
					<p class="text-sm text-muted-foreground">{$t("admin.settings.field_two_factor_enabled_hint")}</p>
				</div>
				<Switch id="two_factor_enabled" bind:checked={twoFactorEnabled} />
			</div>
			{#if twoFactorEnabled}
				<div>
					<Button href={twoFactorManage} variant="outline">{$t("admin.settings.two_factor_manage")}</Button>
				</div>
			{/if}
			<div class="flex items-center justify-between gap-4 sm:max-w-md">
				<div>
					<Label for="require_admin_2fa">{$t("admin.settings.field_require_admin_2fa")}</Label>
					<p class="text-sm text-muted-foreground">{$t("admin.settings.field_require_admin_2fa_hint")}</p>
				</div>
				<Switch id="require_admin_2fa" bind:checked={require2fa} />
			</div>
		</Card.Content>
	</Card.Root>

	<div class="mt-6">
		<Button type="submit">{$t("admin.settings.save")}</Button>
	</div>
</form>
