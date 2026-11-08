<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Table from "@/components/ui/table";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import PlusIcon from "@lucide/svelte/icons/plus";

	let { currentTeam, projects, flash = {} } = $props();

	const canWrite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
</script>

<nav class="mb-4 flex items-center gap-1 text-sm text-muted-foreground">
	<a href={`/teams/${currentTeam.id}/dashboard`} class="hover:underline">{currentTeam.name}</a>
	<ChevronRightIcon class="size-4" />
	<span class="text-foreground">{$t("project.title")}</span>
</nav>

<Card.Root>
	<Card.Header>
		<div class="flex items-start justify-between gap-4">
			<div>
				<Card.Title>{$t("project.title")}</Card.Title>
				<Card.Description>{$t("project.subtitle")}</Card.Description>
			</div>
			{#if canWrite}
				<Button href={`/teams/${currentTeam.id}/projects/create`}>
					<PlusIcon />
					{$t("project.new")}
				</Button>
			{/if}
		</div>
	</Card.Header>
	<Card.Content>
		{#if projects.length === 0}
			<p class="text-sm text-muted-foreground">{$t("project.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>{$t("project.name")}</Table.Head>
						<Table.Head>{$t("project.description")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each projects as project (project.id)}
						<Table.Row>
							<Table.Cell>
								<a
									class="font-medium hover:underline"
									href={`/teams/${currentTeam.id}/projects/${project.id}`}
								>
									{project.name}
								</a>
							</Table.Cell>
							<Table.Cell class="text-muted-foreground">{project.description}</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Card.Content>
</Card.Root>
