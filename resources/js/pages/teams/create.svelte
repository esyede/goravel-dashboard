<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
	import SettingsSection from "@/components/app/settings-section.svelte";

	let { errors = {} } = $props();

	let name = $state("");
	let processing = $state(false);

	function onsubmit(event) {
		event.preventDefault();
		router.post("/teams", { name }, { onStart: () => (processing = true), onFinish: () => (processing = false) });
	}
</script>

<PageHeader title={$t("team.create.title")} />

<div class="grid gap-4">
	<SettingsSection title={$t("team.create.name")} description={$t("team.create.subtitle")}>
		<form {onsubmit} class="grid max-w-md gap-3">
			<Label for="name" class="sr-only">{$t("team.create.name")}</Label>
			<Input id="name" name="name" bind:value={name} required autofocus aria-invalid={Boolean(errors.name)} />
			{#if errors.name}
				<p class="text-sm text-destructive">{errors.name}</p>
			{/if}
			<div>
				<Button type="submit" disabled={processing}>{$t("team.create.submit")}</Button>
			</div>
		</form>
	</SettingsSection>
</div>
