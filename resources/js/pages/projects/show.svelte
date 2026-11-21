<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import PageHeader from "@/components/app/page-header.svelte";
	import Panel from "@/components/app/panel.svelte";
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

<div class="grid gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
	<Panel title={$t("project.description")}>
		{#if project.description}
			<p class="text-sm leading-relaxed whitespace-pre-line">{project.description}</p>
		{:else}
			<p class="text-sm text-muted-foreground">{$t("project.empty_description")}</p>
		{/if}
	</Panel>

	<Panel title={$t("project.details")} flush>
		<dl class="text-sm">
			<div class="flex justify-between gap-4 border-b px-4 py-2.5">
				<dt class="text-muted-foreground">{$t("project.team")}</dt>
				<dd class="truncate font-medium">{currentTeam.name}</dd>
			</div>
			<div class="flex justify-between gap-4 border-b px-4 py-2.5">
				<dt class="text-muted-foreground">{$t("project.column_created")}</dt>
				<dd class="tabular-nums">{project.createdAt?.slice(0, 16) || "—"}</dd>
			</div>
			<div class="flex justify-between gap-4 px-4 py-2.5">
				<dt class="text-muted-foreground">{$t("project.column_updated")}</dt>
				<dd class="tabular-nums">{project.updatedAt?.slice(0, 16) || "—"}</dd>
			</div>
		</dl>
	</Panel>
</div>
