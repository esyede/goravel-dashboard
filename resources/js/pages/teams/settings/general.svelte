<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";

	let { currentTeam, errors = {} } = $props();

	// svelte-ignore state_referenced_locally
	let name = $state(currentTeam.name);

	function rename(event) {
		event.preventDefault();
		router.patch(`/teams/${currentTeam.id}`, { name });
	}

	function destroy() {
		router.delete(`/teams/${currentTeam.id}`);
	}
</script>

<Card.Root class="mx-auto max-w-2xl">
	<Card.Header>
		<Card.Title>{$t("team.settings.general.title")}</Card.Title>
		<Card.Description>{$t("team.settings.general.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
	<form onsubmit={rename}>
		<div class="grid gap-2">
			<Label for="name">{$t("team.settings.general.name")}</Label>
			<Input
				id="name"
				name="name"
				bind:value={name}
				required
				disabled={!currentTeam.permissions.manage_settings}
			/>
			{#if errors.name}
				<p class="text-sm text-destructive">{errors.name}</p>
			{/if}
		</div>
		{#if currentTeam.permissions.manage_settings}
			<Button type="submit" class="mt-4">{$t("team.settings.general.save")}</Button>
		{/if}
	</form>

	{#if currentTeam.isOwner}
		<hr class="my-6 border-t" />
		<h3 class="text-sm font-medium">{$t("team.settings.general.delete_title")}</h3>
		<p class="mt-1 text-sm text-muted-foreground">{$t("team.settings.general.delete_body")}</p>
		<Dialog.Root>
			<Dialog.Trigger>
				{#snippet child({ props })}
					<Button variant="destructive" class="mt-3" {...props}>
						{$t("team.settings.general.delete_title")}
					</Button>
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
					<Button variant="destructive" onclick={destroy}>
						{$t("team.settings.general.delete_title")}
					</Button>
				</Dialog.Footer>
			</Dialog.Content>
		</Dialog.Root>
	{/if}
	</Card.Content>
</Card.Root>
