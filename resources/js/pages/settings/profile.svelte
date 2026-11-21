<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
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

<div class="grid max-w-3xl gap-6">
	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("settings.profile.details_title")}</Card.Title>
		</Card.Header>
		<Card.Content>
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
				<div class="flex justify-end">
					<Button type="submit" disabled={processing}>{$t("settings.profile.save")}</Button>
				</div>
			</form>
		</Card.Content>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("settings.profile.email_title")}</Card.Title>
			<Card.Description>{$t("settings.profile.email_body")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<p class="mb-4 text-sm">
				<span class="rounded-md bg-muted px-2 py-1 font-medium">{auth.user.email}</span>
			</p>
			<form onsubmit={changeEmail} class="grid gap-2 sm:grid-cols-[1fr_auto] sm:items-end sm:gap-3">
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
		</Card.Content>
	</Card.Root>

	{#if twoFactorEnabled}
		<Card.Root>
			<Card.Header>
				<Card.Title>{$t("settings.two_factor.title")}</Card.Title>
				<Card.Description>{$t("settings.two_factor.subtitle")}</Card.Description>
			</Card.Header>
			<Card.Content>
				<Button href="/settings/two-factor" variant="outline" class="self-start">
					<ShieldCheckIcon />
					{$t("settings.profile.two_factor_manage")}
				</Button>
			</Card.Content>
		</Card.Root>
	{/if}

	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("settings.profile.data_title")}</Card.Title>
			<Card.Description>{$t("settings.profile.data_body")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<Button href="/settings/export" download variant="outline" class="self-start">
				<DownloadIcon />
				{$t("settings.profile.export")}
			</Button>
		</Card.Content>
	</Card.Root>

	<Card.Root class="border-destructive/30">
		<Card.Header>
			<Card.Title class="text-destructive">{$t("settings.profile.delete_title")}</Card.Title>
			<Card.Description>{$t("settings.profile.delete_body")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<Dialog.Root>
				<Dialog.Trigger>
					{#snippet child({ props })}
						<Button variant="destructive" class="self-start" {...props}>{$t("settings.profile.delete_action")}</Button>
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
		</Card.Content>
	</Card.Root>
</div>
