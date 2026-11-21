<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import PageHeader from "@/components/app/page-header.svelte";
	import PencilIcon from "@lucide/svelte/icons/pencil";

	let { currentTeam, project } = $props();

	const base = $derived(`/teams/${currentTeam.id}`);
	const canWrite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
</script>

<PageHeader
	title={project.name}
	breadcrumbs={[
		{ label: currentTeam.name, href: `${base}/dashboard` },
		{ label: $t("project.title"), href: `${base}/projects` },
		{ label: project.name },
	]}
>
	{#snippet actions()}
		{#if canWrite}
			<Button variant="outline" href={`${base}/projects/${project.id}/edit`}>
				<PencilIcon />
				{$t("project.actions.edit")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<Card.Root class="max-w-3xl">
	<Card.Header>
		<Card.Description>{$t("project.description")}</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if project.description}
			<p class="text-sm whitespace-pre-line">{project.description}</p>
		{:else}
			<p class="text-sm text-muted-foreground">{$t("project.empty_description")}</p>
		{/if}
	</Card.Content>
</Card.Root>
