<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import CheckIcon from "@lucide/svelte/icons/check";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import PlusIcon from "@lucide/svelte/icons/plus";
	import UserPlusIcon from "@lucide/svelte/icons/user-plus";

	let {
		currentTeam,
		members = 0,
		memberLimit = 5,
		projects = 0,
		pending = 0,
		slotsUsed = 0,
		checklist = {},
		activity = [],
	} = $props();

	const canProjects = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
	const canMembers = $derived(currentTeam.isOwner || currentTeam.permissions.manage_members);
	const full = $derived(slotsUsed >= memberLimit);
	const almostFull = $derived(!full && slotsUsed >= memberLimit - 1);
	const pct = $derived(Math.min(100, Math.round((slotsUsed / memberLimit) * 100)));
	const done = $derived(Boolean(checklist.project && checklist.invite && checklist.rename));

	const steps = $derived([
		{
			done: checklist.project,
			label: "team.dashboard.checklist_project",
			href: `/teams/${currentTeam.id}/projects/create`,
		},
		{
			done: checklist.invite,
			label: "team.dashboard.checklist_invite",
			href: `/teams/${currentTeam.id}/settings/members`,
		},
		{
			done: checklist.rename,
			label: "team.dashboard.checklist_rename",
			href: `/teams/${currentTeam.id}/settings/general`,
		},
	]);
</script>

<div class="flex items-start justify-between gap-4">
	<div>
		<h1 class="text-2xl font-semibold">{currentTeam.name}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{$t("team.dashboard.subtitle")}</p>
	</div>
	<div class="flex gap-2">
		{#if canMembers}
			<Button variant="outline" href={`/teams/${currentTeam.id}/settings/members`}>
				<UserPlusIcon />
				{$t("team.dashboard.invite_member")}
			</Button>
		{/if}
		{#if canProjects}
			<Button href={`/teams/${currentTeam.id}/projects/create`}>
				<PlusIcon />
				{$t("team.dashboard.new_project")}
			</Button>
		{/if}
	</div>
</div>

<div class="mt-6 grid gap-4 md:grid-cols-3">
	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("team.dashboard.members")}</Card.Description>
			<Card.Title class="text-3xl">{members} / {memberLimit}</Card.Title>
		</Card.Header>
		<Card.Content>
			<div class="h-2 w-full rounded-full bg-muted">
				<div
					class="h-2 rounded-full {full
						? 'bg-destructive'
						: almostFull
							? 'bg-yellow-500'
							: 'bg-primary'}"
					style="width: {pct}%"
				></div>
			</div>
			{#if full}
				<p class="mt-2 text-sm text-destructive">{$t("team.dashboard.usage_full")}</p>
			{:else if almostFull}
				<p class="mt-2 text-sm text-yellow-600">{$t("team.dashboard.usage_warn")}</p>
			{/if}
		</Card.Content>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("team.dashboard.projects")}</Card.Description>
			<Card.Title class="text-3xl">{projects}</Card.Title>
		</Card.Header>
		<Card.Content>
			<a class="text-sm text-muted-foreground hover:underline" href={`/teams/${currentTeam.id}/projects`}>
				{$t("team.dashboard.view_projects")}
			</a>
		</Card.Content>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("team.dashboard.pending")}</Card.Description>
			<Card.Title class="text-3xl">{pending}</Card.Title>
		</Card.Header>
		<Card.Content>
			<a
				class="text-sm text-muted-foreground hover:underline"
				href={`/teams/${currentTeam.id}/settings/members`}
			>
				{$t("team.dashboard.view_members")}
			</a>
		</Card.Content>
	</Card.Root>
</div>

{#if !done}
	<Card.Root class="mt-6">
		<Card.Header>
			<Card.Title>{$t("team.dashboard.checklist_title")}</Card.Title>
		</Card.Header>
		<Card.Content>
			<ul class="grid gap-2">
				{#each steps as step (step.label)}
					<li>
						<a class="flex items-center gap-2 text-sm hover:underline" href={step.href}>
							<span
								class="flex size-5 items-center justify-center rounded-full border {step.done
									? 'border-primary bg-primary text-primary-foreground'
									: 'border-input'}"
							>
								{#if step.done}
									<CheckIcon class="size-3" />
								{/if}
							</span>
							<span class={step.done ? "text-muted-foreground line-through" : ""}>{$t(step.label)}</span>
							<ChevronRightIcon class="size-4 text-muted-foreground" />
						</a>
					</li>
				{/each}
			</ul>
		</Card.Content>
	</Card.Root>
{/if}

<Card.Root class="mt-6">
	<Card.Header>
		<Card.Title>{$t("team.dashboard.activity")}</Card.Title>
	</Card.Header>
	<Card.Content>
		{#if activity.length === 0}
			<p class="text-sm text-muted-foreground">{$t("team.dashboard.activity_empty")}</p>
		{:else}
			<ul class="space-y-2">
				{#each activity as entry (entry.id)}
					<li class="flex items-baseline justify-between gap-4 text-sm">
						<span>
							<code class="text-xs">{entry.action}</code>
							{#if entry.actorName}
								<span class="ml-1 text-muted-foreground">{entry.actorName}</span>
							{/if}
							{#if entry.subjectType === "project" && entry.subjectId}
								<a
									class="ml-1 text-primary hover:underline"
									href={`/teams/${currentTeam.id}/projects/${entry.subjectId}`}
								>
									#{$t("team.dashboard.activity_project")}
								</a>
							{/if}
						</span>
						<span class="shrink-0 text-xs text-muted-foreground">{entry.createdAt}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</Card.Content>
</Card.Root>
