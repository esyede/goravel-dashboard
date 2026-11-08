<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Card from "@/components/ui/card";

	let { twoFactor = { confirmed: false }, flash = {} } = $props();

	let confirmCode = $state("");
	let disableCode = $state("");

	const setup = $derived(flash.twoFactorSetup || null);
	const recoveryCodes = $derived(flash.recoveryCodes || []);

	function enable() {
		router.post("/admin/settings/two-factor/enable");
	}

	function confirm(event) {
		event.preventDefault();
		router.post("/admin/settings/two-factor/enable", { code: confirmCode });
	}

	function regenerate() {
		router.post("/admin/settings/two-factor/recovery-codes");
	}

	function disable(event) {
		event.preventDefault();
		router.post("/admin/settings/two-factor/disable", { code: disableCode });
	}
</script>

<div>
	<h1 class="text-2xl font-semibold">{$t("settings.two_factor.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("settings.two_factor.subtitle")}</p>
</div>

{#if recoveryCodes.length > 0}
	<Card.Root class="mt-6 border-primary">
		<Card.Header>
			<Card.Title>{$t("settings.two_factor.recovery_title")}</Card.Title>
			<Card.Description>{$t("settings.two_factor.recovery_warning")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<ul class="grid gap-1 font-mono text-sm sm:grid-cols-2">
				{#each recoveryCodes as code (code)}
					<li>{code}</li>
				{/each}
			</ul>
		</Card.Content>
	</Card.Root>
{/if}

{#if setup}
	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("settings.two_factor.enable_title")}</Card.Title>
			<Card.Description>{$t("settings.two_factor.scan_hint")}</Card.Description>
		</Card.Header>
		<Card.Content class="grid gap-4 sm:max-w-md">
			<img src={setup.qr} alt="QR" class="size-44 rounded-md border bg-white p-2" />
			<div class="grid gap-2">
				<Label>{$t("settings.two_factor.manual_secret")}</Label>
				<p class="break-all rounded-md border bg-muted px-3 py-2 font-mono text-sm">{setup.secret}</p>
			</div>
			<form onsubmit={confirm} class="grid gap-4">
				<div class="grid gap-2">
					<Label for="confirm-code">{$t("settings.two_factor.confirm_label")}</Label>
					<Input id="confirm-code" bind:value={confirmCode} autocomplete="one-time-code" class="text-center tracking-widest" required />
				</div>
				<div>
					<Button type="submit">{$t("settings.two_factor.confirm")}</Button>
				</div>
			</form>
		</Card.Content>
	</Card.Root>
{:else if twoFactor.confirmed}
	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>
				{$t("settings.two_factor.status_title")}
				<Badge>{$t("settings.two_factor.status_on")}</Badge>
			</Card.Title>
			<Card.Description>{$t("settings.two_factor.recovery_hint")}</Card.Description>
		</Card.Header>
		<Card.Content class="grid gap-4 sm:max-w-md">
			<div>
				<Button variant="outline" onclick={regenerate}>{$t("settings.two_factor.regenerate")}</Button>
			</div>
			<form onsubmit={disable} class="grid gap-4">
				<div class="grid gap-2">
					<Label for="disable-code">{$t("settings.two_factor.disable_label")}</Label>
					<Input id="disable-code" bind:value={disableCode} autocomplete="one-time-code" required />
					<p class="text-xs text-muted-foreground">{$t("settings.two_factor.disable_hint")}</p>
				</div>
				<div>
					<Button type="submit" variant="destructive">{$t("settings.two_factor.disable")}</Button>
				</div>
			</form>
		</Card.Content>
	</Card.Root>
{:else}
	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("settings.two_factor.status_title")} <Badge variant="secondary">{$t("settings.two_factor.status_off")}</Badge></Card.Title>
			<Card.Description>{$t("settings.two_factor.enable_hint")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<Button onclick={enable}>{$t("settings.two_factor.enable")}</Button>
		</Card.Content>
	</Card.Root>
{/if}
