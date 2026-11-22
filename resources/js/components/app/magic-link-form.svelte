<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import ArrowLeftIcon from "@lucide/svelte/icons/arrow-left";
	import PageTitle from "@/components/app/page-title.svelte";

	// Shared by the member and admin login pages: both mail a magic link.
	// prefix is the i18n namespace ("auth.login" / "admin.login").
	let { action, prefix, errors = {}, flash = {} } = $props();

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

<PageTitle title={$t(sent ? `${prefix}.check_email_title` : `${prefix}.title`)} />

{#if sent}
	<Card.Header>
		<Card.Title class="text-lg">{$t(`${prefix}.check_email_title`)}</Card.Title>
		<Card.Description>{$t(`${prefix}.check_email_body`)}</Card.Description>
	</Card.Header>
	<Card.Content class="grid gap-4">
		<p class="text-sm text-muted-foreground">{$t(flash.success)}</p>
		<Button variant="outline" class="justify-self-start" onclick={() => (retry = true)}>
			<ArrowLeftIcon />
			{$t("auth.login.use_other_email")}
		</Button>
	</Card.Content>
{:else}
	<Card.Header>
		<Card.Title class="text-lg">{$t(`${prefix}.title`)}</Card.Title>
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
