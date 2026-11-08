<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Textarea } from "@/components/ui/textarea";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";

	let { currentTeam, project, errors = {} } = $props();

	const canWrite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);

	// svelte-ignore state_referenced_locally
	let name = $state(project.name);
	// svelte-ignore state_referenced_locally
	let description = $state(project.description);

	function onsubmit(event) {
		event.preventDefault();
		router.patch(`/teams/${currentTeam.id}/projects/${project.id}`, { name, description });
	}

	function destroy() {
		router.delete(`/teams/${currentTeam.id}/projects/${project.id}`);
	}
</script>

<nav class="mb-4 flex items-center gap-1 text-sm text-muted-foreground">
	<a href={`/teams/${currentTeam.id}/dashboard`} class="hover:underline">{currentTeam.name}</a>
	<ChevronRightIcon class="size-4" />
	<a href={`/teams/${currentTeam.id}/projects`} class="hover:underline">{$t("project.title")}</a>
	<ChevronRightIcon class="size-4" />
	<span class="text-foreground">{project.name}</span>
</nav>

<Card.Root class="mx-auto max-w-md">
	<Card.Header>
		<Card.Title>{$t("project.edit.title")}</Card.Title>
		<Card.Description>{$t("project.edit.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
		<form {onsubmit}>
			<div class="grid gap-2">
				<Label for="name">{$t("project.name")}</Label>
				<Input id="name" name="name" bind:value={name} maxlength={120} required disabled={!canWrite} />
				{#if errors.name}
					<p class="text-sm text-destructive">{errors.name}</p>
				{/if}
			</div>
			<div class="mt-4 grid gap-2">
				<Label for="description">{$t("project.description")}</Label>
				<Textarea
					id="description"
					name="description"
					bind:value={description}
					maxlength={2000}
					disabled={!canWrite}
				/>
				{#if errors.description}
					<p class="text-sm text-destructive">{errors.description}</p>
				{/if}
			</div>
			{#if canWrite}
				<Button type="submit" class="mt-4 w-full">{$t("project.edit.submit")}</Button>
			{/if}
		</form>

		{#if canWrite}
			<Dialog.Root>
				<Dialog.Trigger>
					{#snippet child({ props })}
						<Button variant="destructive" class="mt-4 w-full" {...props}>
							{$t("project.delete.title")}
						</Button>
					{/snippet}
				</Dialog.Trigger>
				<Dialog.Content>
					<Dialog.Header>
						<Dialog.Title>{$t("project.delete.title")}</Dialog.Title>
						<Dialog.Description>{$t("project.delete.body")}</Dialog.Description>
					</Dialog.Header>
					<Dialog.Footer>
						<Dialog.Close>
							{#snippet child({ props })}
								<Button variant="outline" {...props}>{$t("project.delete.cancel")}</Button>
							{/snippet}
						</Dialog.Close>
						<Button variant="destructive" onclick={destroy}>{$t("project.delete.confirm")}</Button>
					</Dialog.Footer>
				</Dialog.Content>
			</Dialog.Root>
		{/if}
	</Card.Content>
</Card.Root>
