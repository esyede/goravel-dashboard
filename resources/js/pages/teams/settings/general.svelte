<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";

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

<PageHeader title={$t("team.settings.general.title")} description={$t("team.settings.general.subtitle")} />

<div class="grid max-w-2xl gap-6">
	<Card.Root>
		<Card.Content>
			<form onsubmit={rename} class="grid gap-5">
				<div class="grid gap-2">
					<Label for="name">{$t("team.settings.general.name")}</Label>
					<Input id="name" name="name" bind:value={name} required disabled={!canEdit} aria-invalid={Boolean(errors.name)} />
					{#if errors.name}
						<p class="text-sm text-destructive">{errors.name}</p>
					{/if}
				</div>
				{#if canEdit}
					<div class="flex justify-end">
						<Button type="submit" disabled={processing || name.trim() === ""}>
							{$t("team.settings.general.save")}
						</Button>
					</div>
				{/if}
			</form>
		</Card.Content>
	</Card.Root>

	{#if currentTeam.isOwner}
		<Card.Root class="border-destructive/30">
			<Card.Header>
				<Card.Title class="text-destructive">{$t("team.settings.general.delete_title")}</Card.Title>
				<Card.Description>{$t("team.settings.general.delete_body")}</Card.Description>
			</Card.Header>
			<Card.Content>
				<Dialog.Root>
					<Dialog.Trigger>
						{#snippet child({ props })}
							<Button variant="destructive" class="self-start" {...props}>{$t("team.settings.general.delete_title")}</Button>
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
			</Card.Content>
		</Card.Root>
	{/if}
</div>
