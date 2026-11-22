<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Select from "@/components/ui/select";
	import PageTitle from "@/components/app/page-title.svelte";

	let { errors = {}, auth } = $props();

	let name = $state("");
	// svelte-ignore state_referenced_locally
	let locale = $state(auth.user.locale || "en");
	let terms = $state(false);
	let processing = $state(false);

	function onsubmit(event) {
		event.preventDefault();
		router.post(
			"/onboarding",
			{ name, locale, terms: terms ? "1" : "" },
			{ onStart: () => (processing = true), onFinish: () => (processing = false) },
		);
	}
</script>

<PageTitle title={$t("auth.onboarding.title")} />

<Card.Header class="text-center">
	<Card.Title class="text-xl">{$t("auth.onboarding.title")}</Card.Title>
	<Card.Description>{$t("auth.onboarding.subtitle")}</Card.Description>
</Card.Header>
<Card.Content>
	<form {onsubmit} class="grid gap-4">
		<div class="grid gap-2">
			<Label for="name">{$t("auth.onboarding.name")}</Label>
			<Input id="name" name="name" bind:value={name} required autocomplete="name" />
			{#if errors.name}
				<p class="text-sm text-destructive">{errors.name}</p>
			{/if}
		</div>
		<div class="grid gap-2">
			<Label for="locale">{$t("app.locale.label")}</Label>
			<Select.Root type="single" bind:value={locale}>
				<Select.Trigger class="w-full" id="locale">
					{$t(locale === "id" ? "app.locale.id" : "app.locale.en")}
				</Select.Trigger>
				<Select.Content>
					<Select.Item value="en">{$t("app.locale.en")}</Select.Item>
					<Select.Item value="id">{$t("app.locale.id")}</Select.Item>
				</Select.Content>
			</Select.Root>
		</div>
		<div class="grid gap-2">
			<label class="flex items-start gap-2 text-sm text-muted-foreground">
				<input type="checkbox" bind:checked={terms} class="mt-0.5 size-4 shrink-0 accent-primary" />
				<span>
					{$t("auth.onboarding.consent")}
					<a href="/terms" target="_blank" class="text-foreground underline underline-offset-4">{$t("app.footer.terms")}</a>
					&amp;
					<a href="/privacy" target="_blank" class="text-foreground underline underline-offset-4">{$t("app.footer.privacy")}</a>
				</span>
			</label>
			{#if errors.terms}
				<p class="text-sm text-destructive">{errors.terms}</p>
			{/if}
		</div>
		<Button type="submit" class="w-full" disabled={processing}>{$t("auth.onboarding.submit")}</Button>
	</form>
</Card.Content>
