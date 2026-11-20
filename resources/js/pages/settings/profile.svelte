<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { mode, toggleMode } from "mode-watcher";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import MoonIcon from "@lucide/svelte/icons/moon";
	import SunIcon from "@lucide/svelte/icons/sun";

	let { auth, errors = {}, twoFactorEnabled = false } = $props();

	// svelte-ignore state_referenced_locally
	let name = $state(auth.user.name);
	// svelte-ignore state_referenced_locally
	let locale = $state(auth.user.locale);
	let email = $state("");
	let confirmText = $state("");

	function onsubmit(event) {
		event.preventDefault();
		router.patch("/settings/profile", { name, locale });
	}

	function changeEmail(event) {
		event.preventDefault();
		router.post("/settings/email", { email }, { onSuccess: () => (email = "") });
	}

	function deleteAccount() {
		router.delete("/settings/profile", { data: { confirm: confirmText } });
	}
</script>

<div class="mx-auto max-w-md">
	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("settings.profile.title")}</Card.Title>
			<Card.Description>{$t("settings.profile.subtitle")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<form {onsubmit}>
				<div class="grid gap-2">
					<Label for="name">{$t("settings.profile.name")}</Label>
					<Input id="name" name="name" bind:value={name} required />
					{#if errors.name}
						<p class="text-sm text-destructive">{errors.name}</p>
					{/if}
				</div>
				<div class="mt-4 grid gap-2">
					<Label for="locale">{$t("settings.profile.locale")}</Label>
					<select
						id="locale"
						name="locale"
						bind:value={locale}
						class="flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-sm"
					>
						<option value="en">{$t("app.locale.en")}</option>
						<option value="id">{$t("app.locale.id")}</option>
					</select>
					{#if errors.locale}
						<p class="text-sm text-destructive">{errors.locale}</p>
					{/if}
				</div>
				<div class="mt-4 grid gap-2">
					<Label>{$t("settings.profile.theme")}</Label>
					<Button variant="outline" type="button" onclick={toggleMode}>
						{#if mode.current === "light"}
							<MoonIcon />
						{:else}
							<SunIcon />
						{/if}
						{$t("app.theme.toggle")}
					</Button>
				</div>
				<Button type="submit" class="mt-4 w-full">{$t("settings.profile.save")}</Button>
			</form>

			<hr class="my-6 border-t" />
			<h3 class="text-sm font-medium">{$t("settings.profile.email_title")}</h3>
			<p class="mt-1 text-sm text-muted-foreground">{auth.user.email}</p>
			<p class="mt-1 text-sm text-muted-foreground">{$t("settings.profile.email_body")}</p>
			<form onsubmit={changeEmail}>
				<div class="mt-3 grid gap-2">
					<Label for="email">{$t("settings.profile.email_label")}</Label>
					<Input id="email" name="email" type="email" bind:value={email} required />
					{#if errors.email}
						<p class="text-sm text-destructive">{errors.email}</p>
					{/if}
				</div>
				<Button type="submit" variant="outline" class="mt-3 w-full">
					{$t("settings.profile.email_submit")}
				</Button>
			</form>

			{#if twoFactorEnabled}
				<hr class="my-6 border-t" />
				<h3 class="text-sm font-medium">{$t("settings.two_factor.title")}</h3>
				<p class="mt-1 text-sm text-muted-foreground">{$t("settings.two_factor.subtitle")}</p>
				<Button href="/settings/two-factor" variant="outline" class="mt-3 w-full">
					{$t("settings.profile.two_factor_manage")}
				</Button>
			{/if}

			<hr class="my-6 border-t" />
			<h3 class="text-sm font-medium">{$t("settings.profile.data_title")}</h3>
			<p class="mt-1 text-sm text-muted-foreground">{$t("settings.profile.data_body")}</p>
			<Button href="/settings/export" download variant="outline" class="mt-3 w-full">
				{$t("settings.profile.export")}
			</Button>

			<h3 class="mt-6 text-sm font-medium text-destructive">{$t("settings.profile.delete_title")}</h3>
			<p class="mt-1 text-sm text-muted-foreground">{$t("settings.profile.delete_body")}</p>
			<Dialog.Root>
				<Dialog.Trigger>
					{#snippet child({ props })}
						<Button variant="destructive" class="mt-3 w-full" {...props}>
							{$t("settings.profile.delete_action")}
						</Button>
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
						<Button variant="destructive" disabled={confirmText !== "DELETE"} onclick={deleteAccount}>
							{$t("settings.profile.delete_submit")}
						</Button>
					</Dialog.Footer>
				</Dialog.Content>
			</Dialog.Root>
		</Card.Content>
	</Card.Root>
</div>
