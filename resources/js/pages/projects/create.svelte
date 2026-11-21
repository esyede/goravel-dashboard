<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Textarea } from "@/components/ui/textarea";
	import PageHeader from "@/components/app/page-header.svelte";
	import SettingsSection from "@/components/app/settings-section.svelte";

	let { currentTeam, errors = {} } = $props();

	const base = $derived(`/teams/${currentTeam.id}`);

	let name = $state("");
	let description = $state("");
	let processing = $state(false);

	function onsubmit(event) {
		event.preventDefault();
		router.post(
			`${base}/projects/create`,
			{ name, description },
			{ onStart: () => (processing = true), onFinish: () => (processing = false) },
		);
	}
</script>

<PageHeader
	title={$t("project.create.title")}
	breadcrumbs={[
		{ label: currentTeam.name, href: `${base}/dashboard` },
		{ label: $t("project.title"), href: `${base}/projects` },
		{ label: $t("project.create.title") },
	]}
/>

<form {onsubmit} class="grid gap-4">
	<SettingsSection title={$t("project.details")} description={$t("project.create.subtitle")}>
		<div class="grid gap-5">
			<div class="grid gap-2">
				<Label for="name">{$t("project.name")}</Label>
				<Input id="name" name="name" bind:value={name} maxlength={120} required aria-invalid={Boolean(errors.name)} />
				{#if errors.name}
					<p class="text-sm text-destructive">{errors.name}</p>
				{/if}
			</div>
			<div class="grid gap-2">
				<Label for="description">{$t("project.description")}</Label>
				<Textarea
					id="description"
					name="description"
					rows={6}
					bind:value={description}
					maxlength={2000}
					aria-invalid={Boolean(errors.description)}
				/>
				{#if errors.description}
					<p class="text-sm text-destructive">{errors.description}</p>
				{/if}
			</div>
			<div class="flex gap-2">
				<Button type="submit" disabled={processing}>{$t("project.create.submit")}</Button>
				<Button variant="ghost" href={`${base}/projects`}>{$t("project.delete.cancel")}</Button>
			</div>
		</div>
	</SettingsSection>
</form>
