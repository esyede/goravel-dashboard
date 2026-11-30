<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
	import Frame from "@/components/app/frame.svelte";
	import * as Tabs from "@/components/ui/tabs";
	import { hashTab } from "@/lib/hash-tab.svelte.js";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import ShieldCheckIcon from "@lucide/svelte/icons/shield-check";
	import UserIcon from "@lucide/svelte/icons/user";
	import MailIcon from "@lucide/svelte/icons/mail";
	import DatabaseIcon from "@lucide/svelte/icons/database";

	let { auth, errors = {}, twoFactorEnabled = false, features = {} } = $props();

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

	// Admin feature switches decide which tabs exist (snapshot on load).
	// svelte-ignore state_referenced_locally
	const canExport = features.data_export !== false;
	// svelte-ignore state_referenced_locally
	const canDelete = features.account_deletion !== false;
	const tabs = [
		{ value: "profile", label: "settings.profile.details_title", icon: UserIcon },
		// svelte-ignore state_referenced_locally
		...(features.email_change !== false ? [{ value: "email", label: "settings.profile.email_title", icon: MailIcon }] : []),
		...(canExport || canDelete ? [{ value: "data", label: "settings.profile.data_tab", icon: DatabaseIcon }] : []),
	];
	const tab = hashTab(tabs.map((item) => item.value));

	// Jump to the tab that holds a validation error.
	$effect(() => {
		if (errors.name || errors.locale) {
			tab.value = "profile";
		} else if (errors.email) {
			tab.value = "email";
		} else if (errors.confirm) {
			tab.value = "data";
		}
	});
</script>

<PageHeader title={$t("settings.profile.title")} description={$t("settings.profile.subtitle")}>
	{#snippet actions()}
		{#if twoFactorEnabled}
			<Button href="/settings/two-factor" variant="outline" size="sm">
				<ShieldCheckIcon />
				{$t("settings.profile.two_factor_manage")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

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

	<Tabs.Content value="profile">
		<form {onsubmit}>
			<Frame title={$t("settings.profile.details_title")} description={$t("settings.profile.details_help")} footer={profileFooter}>
				<div class="grid max-w-2xl gap-5 sm:grid-cols-2">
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
			</Frame>
		</form>
	</Tabs.Content>

	<Tabs.Content value="email">
		<form onsubmit={changeEmail}>
			<Frame title={$t("settings.profile.email_title")} description={$t("settings.profile.email_body")} footer={emailFooter}>
				<div class="grid max-w-xl gap-5">
					<div class="grid gap-1">
						<span class="text-sm text-muted-foreground">{$t("settings.profile.current_email")}</span>
						<span class="font-medium">{auth.user.email}</span>
					</div>
					<div class="grid gap-2">
						<Label for="email">{$t("settings.profile.email_label")}</Label>
						<Input id="email" name="email" type="email" bind:value={email} required aria-invalid={Boolean(errors.email)} />
						{#if errors.email}
							<p class="text-sm text-destructive">{errors.email}</p>
						{/if}
					</div>
				</div>
			</Frame>
		</form>
	</Tabs.Content>

	<Tabs.Content value="data" class="grid gap-4">
		{#if canExport}
			<Frame title={$t("settings.profile.export_title")} description={$t("settings.profile.data_body")}>
				<Button href="/settings/export" download variant="outline" size="sm">
					<DownloadIcon />
					{$t("settings.profile.export")}
				</Button>
			</Frame>
		{/if}

		{#if canDelete}
		<Frame title={$t("settings.profile.delete_title")} description={$t("settings.profile.delete_body")} tone="danger">
			<Dialog.Root>
				<Dialog.Trigger>
					{#snippet child({ props })}
						<Button variant="destructive" size="sm" {...props}>{$t("settings.profile.delete_action")}</Button>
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
		</Frame>
		{/if}
	</Tabs.Content>
</Tabs.Root>

{#snippet profileFooter()}
	<div class="flex w-full justify-end">
		<Button type="submit" size="sm" disabled={processing}>{$t("settings.profile.save")}</Button>
	</div>
{/snippet}

{#snippet emailFooter()}
	<div class="flex w-full justify-end">
		<Button type="submit" size="sm" variant="outline" disabled={processing}>{$t("settings.profile.email_submit")}</Button>
	</div>
{/snippet}
