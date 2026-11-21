<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import PageHeader from "@/components/app/page-header.svelte";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import FolderKanbanIcon from "@lucide/svelte/icons/folder-kanban";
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

{#if projects.length === 0}
	<Card.Root>
		<Card.Content class="flex flex-col items-center gap-3 py-12 text-center">
			<div class="flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary">
				<FolderKanbanIcon class="size-6" />
			</div>
			<p class="text-sm text-muted-foreground">{$t("project.empty")}</p>
			{#if canWrite}
				<Button href={`${base}/projects/create`} variant="outline">
					<PlusIcon />
					{$t("project.new")}
				</Button>
			{/if}
		</Card.Content>
	</Card.Root>
{:else}
	<Card.Root class="py-0">
		<ul class="divide-y">
			{#each projects as project (project.id)}
				<li>
					<a
						href={`${base}/projects/${project.id}`}
						class="flex items-center gap-4 px-6 py-4 transition-colors hover:bg-muted/50"
					>
						<div class="flex size-9 shrink-0 items-center justify-center rounded-md bg-primary/10 text-primary">
							<FolderKanbanIcon class="size-4" />
						</div>
						<div class="min-w-0 flex-1">
							<p class="truncate font-medium">{project.name}</p>
							{#if project.description}
								<p class="truncate text-sm text-muted-foreground">{project.description}</p>
							{/if}
						</div>
						<ChevronRightIcon class="size-4 shrink-0 text-muted-foreground" />
					</a>
				</li>
			{/each}
		</ul>
	</Card.Root>
{/if}
