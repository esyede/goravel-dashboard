<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
	import SettingsSection from "@/components/app/settings-section.svelte";
	import TeamSettingsNav from "@/components/app/team-settings-nav.svelte";

	let { currentTeam, errors = {} } = $props();

	const canEdit = $derived(currentTeam.permissions.manage_settings);

	// svelte-ignore state_referenced_locally
	let name = $state(currentTeam.name);
	let processing = $state(false);

	const track = { onStart: () => (processing = true), onFinish: () => (processing = false) };

	function rename(event) {
		event.preventDefault();
		router.patch(`/teams/${currentTeam.id}`, { name }, track);
	}

	function destroy() {
		router.delete(`/teams/${currentTeam.id}`, track);
	}
</script>

<PageHeader
	title={$t("team.settings.general.title")}
	description={$t("team.settings.general.subtitle")}
	breadcrumbs={[{ label: currentTeam.name, href: `/teams/${currentTeam.id}/dashboard` }, { label: $t("team.settings.general.title") }]}
/>

<TeamSettingsNav team={currentTeam} active="general" />

<div class="grid gap-4">
	<SettingsSection title={$t("team.settings.general.name")} description={$t("team.settings.general.name_help")}>
		<form onsubmit={rename} class="grid max-w-md gap-3">
			<Label for="name" class="sr-only">{$t("team.settings.general.name")}</Label>
			<Input id="name" name="name" bind:value={name} required disabled={!canEdit} aria-invalid={Boolean(errors.name)} />
			{#if errors.name}
				<p class="text-sm text-destructive">{errors.name}</p>
			{/if}
			{#if canEdit}
				<div>
					<Button type="submit" disabled={processing || name.trim() === "" || name === currentTeam.name}>
						{$t("team.settings.general.save")}
					</Button>
				</div>
			{/if}
		</form>
	</SettingsSection>

	{#if currentTeam.isOwner}
		<SettingsSection title={$t("team.settings.general.delete_title")} description={$t("team.settings.general.delete_body")} danger>
			<Dialog.Root>
				<Dialog.Trigger>
					{#snippet child({ props })}
						<Button variant="destructive" {...props}>{$t("team.settings.general.delete_title")}</Button>
					{/snippet}
				</Dialog.Trigger>
				<Dialog.Content>
					<Dialog.Header>
						<Dialog.Title>{$t("team.settings.general.delete_title")}</Dialog.Title>
						<Dialog.Description>{$t("team.settings.general.delete_confirm")}</Dialog.Description>
					</Dialog.Header>
					<Dialog.Footer>
						<Dialog.Close>
							{#snippet child({ props })}
								<Button variant="outline" {...props}>{$t("team.settings.general.delete_cancel")}</Button>
							{/snippet}
						</Dialog.Close>
						<Button variant="destructive" disabled={processing} onclick={destroy}>
							{$t("team.settings.general.delete_title")}
						</Button>
					</Dialog.Footer>
				</Dialog.Content>
			</Dialog.Root>
		</SettingsSection>
	{/if}
</div>
