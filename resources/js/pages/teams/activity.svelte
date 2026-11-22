<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import PageHeader from "@/components/app/page-header.svelte";
	import Panel from "@/components/app/panel.svelte";
	import { activityLabel } from "@/lib/activity";

	let { currentTeam, entries = [], page = 1, pages = 1, total = 0 } = $props();

	const base = $derived(`/teams/${currentTeam.id}/activity`);
</script>

<PageHeader
	title={$t("team.activity.title")}
	description={$t("team.activity.subtitle")}
	breadcrumbs={[{ label: currentTeam.name, href: `/teams/${currentTeam.id}/dashboard` }, { label: $t("team.activity.title") }]}
/>

<Panel flush>
	{#if entries.length === 0}
		<p class="px-4 py-10 text-sm text-muted-foreground">{$t("team.activity.empty")}</p>
	{:else}
		<ul>
			{#each entries as entry (entry.id)}
				<li class="flex items-baseline justify-between gap-3 border-b px-4 py-2.5 text-sm last:border-0">
					<p class="min-w-0 truncate">
						<span class="font-medium">{entry.actorName || $t("team.dashboard.someone")}</span>
						<span class="text-muted-foreground">{activityLabel($t, entry.action)}</span>
					</p>
					<time class="shrink-0 text-xs text-muted-foreground tabular-nums">{entry.createdAt}</time>
				</li>
			{/each}
		</ul>
	{/if}
</Panel>

{#if pages > 1}
	<nav class="flex items-center justify-between gap-3">
		<div class="w-24">
			{#if page > 1}
				<Button variant="outline" size="sm" href={`${base}?page=${page - 1}`}>{$t("team.activity.prev")}</Button>
			{/if}
		</div>
		<p class="text-sm text-muted-foreground">{$t("team.activity.page", { values: { page, pages } })}</p>
		<div class="flex w-24 justify-end">
			{#if page < pages}
				<Button variant="outline" size="sm" href={`${base}?page=${page + 1}`}>{$t("team.activity.next")}</Button>
			{/if}
		</div>
	</nav>
{/if}
