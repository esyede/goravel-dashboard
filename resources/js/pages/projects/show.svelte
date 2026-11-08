<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";

	let { currentTeam, project, flash = {} } = $props();

	const canWrite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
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
		<Card.Title>{project.name}</Card.Title>
		<Card.Description>{$t("project.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
		<p class="text-sm text-muted-foreground">{project.description || $t("project.empty_description")}</p>
		{#if canWrite}
			<Button class="mt-4 w-full" href={`/teams/${currentTeam.id}/projects/${project.id}/edit`}>
				{$t("project.actions.edit")}
			</Button>
		{/if}
	</Card.Content>
</Card.Root>
