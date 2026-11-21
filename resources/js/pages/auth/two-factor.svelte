<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Switch } from "@/components/ui/switch";
	import * as Card from "@/components/ui/card";
	import ShieldCheckIcon from "@lucide/svelte/icons/shield-check";

	let { flash = {} } = $props();

	let code = $state("");
	let useRecovery = $state(false);
	let processing = $state(false);

	function submit(event) {
		event.preventDefault();
		router.post(
			"/login/2fa",
			{ code, use_recovery: useRecovery ? "1" : "" },
			{
				onStart: () => (processing = true),
				onFinish: () => {
					processing = false;
					code = "";
				},
			},
		);
	}
</script>

<Card.Header class="items-center text-center">
	<div class="mx-auto mb-2 flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary">
		<ShieldCheckIcon class="size-6" />
	</div>
	<Card.Title class="text-xl">{$t("auth.two_factor.title")}</Card.Title>
	<Card.Description>
		{useRecovery ? $t("auth.two_factor.recovery_hint") : $t("auth.two_factor.subtitle")}
	</Card.Description>
</Card.Header>
<Card.Content>
	{#if flash.error}
		<p class="mb-4 rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive" role="alert">{$t(flash.error)}</p>
	{/if}
	<form onsubmit={submit} class="grid gap-4">
		<div class="grid gap-2">
			<Label for="code">
				{useRecovery ? $t("auth.two_factor.recovery_label") : $t("auth.two_factor.code_label")}
			</Label>
			<Input
				id="code"
				name="code"
				bind:value={code}
				autocomplete="one-time-code"
				inputmode={useRecovery ? "text" : "numeric"}
				class={useRecovery ? "" : "text-center font-mono text-lg tracking-[0.5em]"}
				required
			/>
		</div>
		<label class="flex items-center gap-3 text-sm">
			<Switch bind:checked={useRecovery} />
			{$t("auth.two_factor.use_recovery")}
		</label>
		<Button type="submit" class="w-full" disabled={processing}>{$t("auth.two_factor.submit")}</Button>
	</form>
</Card.Content>
