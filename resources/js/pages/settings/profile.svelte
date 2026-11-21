<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
	import SettingsSection from "@/components/app/settings-section.svelte";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import ShieldCheckIcon from "@lucide/svelte/icons/shield-check";

	let { auth, errors = {}, twoFactorEnabled = false } = $props();

	const locales = [
		{ value: "en", label: "app.locale.en" },
		{ value: "id", label: "app.locale.id" },
	];

	// svelte-ignore state_referenced_locally
	let name = $state(auth.user.name);
	// svelte-ignore state_referenced_locally
	let locale = $state(auth.user.locale || "en");
	let email = $state("");
	let confirmText = $state("");
	let processing = $state(false);

	const localeLabel = $derived(locales.find((item) => item.value === locale)?.label ?? "app.locale.en");
	const track = { onStart: () => (processing = true), onFinish: () => (processing = false) };

	function onsubmit(event) {
		event.preventDefault();
		router.patch("/settings/profile", { name, locale }, track);
	}

	function changeEmail(event) {
		event.preventDefault();
		router.post("/settings/email", { email }, { ...track, onSuccess: () => (email = "") });
	}

	function deleteAccount() {
		router.delete("/settings/profile", { ...track, data: { confirm: confirmText } });
	}
</script>

<PageHeader title={$t("settings.profile.title")} description={$t("settings.profile.subtitle")} />

<div class="grid gap-4">
	<SettingsSection title={$t("settings.profile.details_title")} description={$t("settings.profile.details_help")}>
		<form {onsubmit} class="grid gap-5">
			<div class="grid gap-5 sm:grid-cols-2">
				<div class="grid gap-2">
					<Label for="name">{$t("settings.profile.name")}</Label>
					<Input id="name" name="name" bind:value={name} required autocomplete="name" aria-invalid={Boolean(errors.name)} />
					{#if errors.name}
						<p class="text-sm text-destructive">{errors.name}</p>
					{/if}
				</div>
				<div class="grid gap-2">
					<Label for="locale">{$t("settings.profile.locale")}</Label>
					<Select.Root type="single" bind:value={locale}>
						<Select.Trigger id="locale" class="w-full">{$t(localeLabel)}</Select.Trigger>
						<Select.Content>
							{#each locales as item (item.value)}
								<Select.Item value={item.value}>{$t(item.label)}</Select.Item>
							{/each}
						</Select.Content>
					</Select.Root>
					{#if errors.locale}
						<p class="text-sm text-destructive">{errors.locale}</p>
					{/if}
				</div>
			</div>
			<div>
				<Button type="submit" disabled={processing}>{$t("settings.profile.save")}</Button>
			</div>
		</form>
	</SettingsSection>

	<SettingsSection title={$t("settings.profile.email_title")} description={$t("settings.profile.email_body")}>
		<p class="mb-4 text-sm">
			<span class="text-muted-foreground">{$t("settings.profile.current_email")}</span>
			<span class="font-medium">{auth.user.email}</span>
		</p>
		<form onsubmit={changeEmail} class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end sm:gap-3">
			<div class="grid gap-2">
				<Label for="email">{$t("settings.profile.email_label")}</Label>
				<Input id="email" name="email" type="email" bind:value={email} required aria-invalid={Boolean(errors.email)} />
			</div>
			<Button type="submit" variant="outline" disabled={processing}>
				{$t("settings.profile.email_submit")}
			</Button>
		</form>
		{#if errors.email}
			<p class="mt-2 text-sm text-destructive">{errors.email}</p>
		{/if}
	</SettingsSection>

	{#if twoFactorEnabled}
		<SettingsSection title={$t("settings.two_factor.title")} description={$t("settings.profile.security_help")}>
			<Button href="/settings/two-factor" variant="outline">
				<ShieldCheckIcon />
				{$t("settings.profile.two_factor_manage")}
			</Button>
		</SettingsSection>
	{/if}

	<SettingsSection title={$t("settings.profile.data_title")} description={$t("settings.profile.data_body")}>
		<Button href="/settings/export" download variant="outline">
			<DownloadIcon />
			{$t("settings.profile.export")}
		</Button>
	</SettingsSection>

	<SettingsSection title={$t("settings.profile.delete_title")} description={$t("settings.profile.delete_body")} danger>
		<Dialog.Root>
			<Dialog.Trigger>
				{#snippet child({ props })}
					<Button variant="destructive" {...props}>{$t("settings.profile.delete_action")}</Button>
				{/snippet}
			</Dialog.Trigger>
			<Dialog.Content>
				<Dialog.Header>
					<Dialog.Title>{$t("settings.profile.delete_dialog_title")}</Dialog.Title>
					<Dialog.Description>{$t("settings.profile.delete_dialog_body")}</Dialog.Description>
				</Dialog.Header>
				<div class="grid gap-2">
					<Label for="delete-confirm">{$t("settings.profile.delete_confirm_label")}</Label>
					<Input id="delete-confirm" bind:value={confirmText} autocomplete="off" />
				</div>
				<Dialog.Footer>
					<Dialog.Close>
						{#snippet child({ props })}
							<Button variant="outline" {...props}>{$t("settings.profile.cancel")}</Button>
						{/snippet}
					</Dialog.Close>
					<Button variant="destructive" disabled={confirmText !== "DELETE" || processing} onclick={deleteAccount}>
						{$t("settings.profile.delete_submit")}
					</Button>
				</Dialog.Footer>
			</Dialog.Content>
		</Dialog.Root>
	</SettingsSection>
</div>
