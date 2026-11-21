<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import MailCheckIcon from "@lucide/svelte/icons/mail-check";
	import ArrowLeftIcon from "@lucide/svelte/icons/arrow-left";

	// Shared by the member and admin login pages: both mail a magic link.
	// prefix is the i18n namespace ("auth.login" / "admin.login").
	let { action, prefix, icon = undefined, errors = {}, flash = {} } = $props();

	let email = $state("");
	let processing = $state(false);
	// Hide the "check your inbox" panel to send a link to another address.
	let retry = $state(false);

	const sent = $derived(Boolean(flash.success) && !retry);

	function onsubmit(event) {
		event.preventDefault();
		router.post(
			action,
			{ email },
			{
				onStart: () => (processing = true),
				onFinish: () => (processing = false),
				onSuccess: () => (retry = false),
			},
		);
	}
</script>

{#if sent}
	<Card.Header class="items-center text-center">
		<div class="mx-auto mb-2 flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary">
			<MailCheckIcon class="size-6" />
		</div>
		<Card.Title class="text-xl">{$t(`${prefix}.check_email_title`)}</Card.Title>
		<Card.Description>{$t(`${prefix}.check_email_body`)}</Card.Description>
	</Card.Header>
	<Card.Content class="grid gap-4 text-center">
		<p class="text-sm text-muted-foreground">{$t(flash.success)}</p>
		<Button variant="ghost" onclick={() => (retry = true)}>
			<ArrowLeftIcon />
			{$t("auth.login.use_other_email")}
		</Button>
	</Card.Content>
{:else}
	<Card.Header class="items-center text-center">
		{#if icon}
			{@const Icon = icon}
			<div class="mx-auto mb-2 flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary">
				<Icon class="size-6" />
			</div>
		{/if}
		<Card.Title class="text-xl">{$t(`${prefix}.title`)}</Card.Title>
		<Card.Description>{$t(`${prefix}.subtitle`)}</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if flash.error}
			<p class="mb-4 rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive" role="alert">{$t(flash.error)}</p>
		{/if}
		<form {onsubmit} class="grid gap-4">
			<div class="grid gap-2">
				<Label for="email">{$t(`${prefix}.email`)}</Label>
				<Input
					id="email"
					type="email"
					name="email"
					bind:value={email}
					required
					autocomplete="email"
					placeholder="you@example.com"
					aria-invalid={Boolean(errors.email)}
				/>
				{#if errors.email}
					<p class="text-sm text-destructive">{errors.email}</p>
				{/if}
			</div>
			<Button type="submit" class="w-full" disabled={processing}>{$t(`${prefix}.submit`)}</Button>
		</form>
	</Card.Content>
{/if}
