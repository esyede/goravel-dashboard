<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Select from "@/components/ui/select";

	let { errors = {}, auth } = $props();

	let name = $state("");
	// svelte-ignore state_referenced_locally
	let locale = $state(auth.user.locale || "en");
	let terms = $state(false);

	function onsubmit(event) {
		event.preventDefault();
		router.post("/onboarding", { name, locale, terms: terms ? "1" : "" });
	}
</script>

<Card.Header>
	<Card.Title>{$t("auth.onboarding.title")}</Card.Title>
	<Card.Description>{$t("auth.onboarding.subtitle")}</Card.Description>
</Card.Header>
<Card.Content>
	<form {onsubmit}>
		<div class="grid gap-2">
			<Label for="name">{$t("auth.onboarding.name")}</Label>
			<Input id="name" name="name" bind:value={name} required autocomplete="name" />
			{#if errors.name}
				<p class="text-sm text-destructive">{errors.name}</p>
			{/if}

			<Label for="locale" class="mt-2">{$t("app.locale.label")}</Label>
			<Select.Root type="single" bind:value={locale}>
				<Select.Trigger class="w-full" id="locale">
					<Select.Value />
				</Select.Trigger>
				<Select.Content>
					<Select.Item value="en">{$t("app.locale.en")}</Select.Item>
					<Select.Item value="id">{$t("app.locale.id")}</Select.Item>
				</Select.Content>
			</Select.Root>

			<label class="mt-4 flex items-start gap-2 text-sm">
				<input type="checkbox" bind:checked={terms} class="mt-0.5" />
				<span>
					{$t("auth.onboarding.consent")}
					<a href="/terms" target="_blank" class="underline">{$t("app.footer.terms")}</a>
					&amp;
					<a href="/privacy" target="_blank" class="underline">{$t("app.footer.privacy")}</a>
				</span>
			</label>
			{#if errors.terms}
				<p class="text-sm text-destructive">{errors.terms}</p>
			{/if}
		</div>
		<Button type="submit" class="mt-4 w-full">{$t("auth.onboarding.submit")}</Button>
	</form>
</Card.Content>
