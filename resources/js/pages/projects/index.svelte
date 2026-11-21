<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import PageHeader from "@/components/app/page-header.svelte";
	import Panel from "@/components/app/panel.svelte";
	import PlusIcon from "@lucide/svelte/icons/plus";

	let { currentTeam, projects } = $props();

	const base = $derived(`/teams/${currentTeam.id}`);
	const canWrite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
</script>

<PageHeader
	title={$t("project.title")}
	description={$t("project.subtitle")}
	breadcrumbs={[{ label: currentTeam.name, href: `${base}/dashboard` }, { label: $t("project.title") }]}
>
	{#snippet actions()}
		{#if canWrite}
			<Button href={`${base}/projects/create`}>
				<PlusIcon />
				{$t("project.new")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<Panel flush>
	{#if projects.length === 0}
		<div class="flex flex-col items-start gap-3 px-4 py-10 sm:flex-row sm:items-center sm:justify-between">
			<p class="text-sm text-muted-foreground">{$t("project.empty")}</p>
			{#if canWrite}
				<Button variant="outline" href={`${base}/projects/create`}>
					<PlusIcon />
					{$t("project.new")}
				</Button>
			{/if}
		</div>
	{:else}
		<table class="w-full text-sm">
			<thead>
				<tr class="border-b text-left text-xs text-muted-foreground">
					<th class="px-4 py-2.5 font-medium">{$t("project.name")}</th>
					<th class="hidden px-4 py-2.5 font-medium md:table-cell">{$t("project.description")}</th>
					<th class="px-4 py-2.5 text-right font-medium">{$t("project.column_updated")}</th>
				</tr>
			</thead>
			<tbody>
				{#each projects as project (project.id)}
					<tr class="border-b last:border-0 hover:bg-muted/40">
						<td class="px-4 py-3 font-medium whitespace-nowrap">
							<a href={`${base}/projects/${project.id}`} class="hover:underline">{project.name}</a>
						</td>
						<td class="hidden w-full max-w-0 truncate px-4 py-3 text-muted-foreground md:table-cell">
							{project.description || "—"}
						</td>
						<td class="px-4 py-3 text-right whitespace-nowrap text-muted-foreground tabular-nums">
							{project.updatedAt?.slice(0, 16) || "—"}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
		<p class="border-t px-4 py-2.5 text-xs text-muted-foreground">
			{$t("project.count", { values: { count: projects.length } })}
		</p>
	{/if}
</Panel>
