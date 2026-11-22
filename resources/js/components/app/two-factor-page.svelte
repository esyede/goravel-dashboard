<script>
	import Frame from "@/components/app/frame.svelte";
	import PageHeader from "@/components/app/page-header.svelte";
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";

	// Shared 2FA management page for both account kinds (user + admin); only the
	// endpoint prefix and the breadcrumb trail differ.
	let { twoFactor = { confirmed: false }, flash = {}, base = "/settings/two-factor", breadcrumbs = [] } = $props();

	let confirmCode = $state("");
	let disableCode = $state("");

	const setup = $derived(flash.twoFactorSetup || null);
	const recoveryCodes = $derived(flash.recoveryCodes || []);

	function enable() {
		router.post(`${base}/enable`);
	}

	function confirm(event) {
		event.preventDefault();
		router.post(`${base}/enable`, { code: confirmCode });
	}

	function regenerate() {
		router.post(`${base}/recovery-codes`);
	}

	function disable(event) {
		event.preventDefault();
		router.post(`${base}/disable`, { code: disableCode });
	}
</script>

<PageHeader title={$t("settings.two_factor.title")} description={$t("settings.two_factor.subtitle")} {breadcrumbs} />

{#if recoveryCodes.length > 0}
	<Frame title={$t("settings.two_factor.recovery_title")} description={$t("settings.two_factor.recovery_warning")}>
			<ul class="grid gap-1 font-mono text-sm sm:grid-cols-2">
				{#each recoveryCodes as code (code)}
					<li>{code}</li>
				{/each}
			</ul>
	</Frame>
{/if}

{#if setup}
	<Frame title={$t("settings.two_factor.enable_title")} description={$t("settings.two_factor.scan_hint")}>
		<div class="grid max-w-md gap-4">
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
		</div>
	</Frame>
{:else if twoFactor.confirmed}
	<Frame description={$t("settings.two_factor.recovery_hint")}>
		{#snippet heading()}{$t("settings.two_factor.status_title")}
				<Badge>{$t("settings.two_factor.status_on")}</Badge>{/snippet}
		<div class="grid max-w-md gap-4">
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
		</div>
	</Frame>
{:else}
	<Frame description={$t("settings.two_factor.enable_hint")}>
		{#snippet heading()}{$t("settings.two_factor.status_title")} <Badge variant="secondary">{$t("settings.two_factor.status_off")}</Badge>{/snippet}
			<Button onclick={enable}>{$t("settings.two_factor.enable")}</Button>
	</Frame>
{/if}
