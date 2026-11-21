<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import PageHeader from "@/components/app/page-header.svelte";
	import CheckIcon from "@lucide/svelte/icons/check";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import PlusIcon from "@lucide/svelte/icons/plus";
	import UserPlusIcon from "@lucide/svelte/icons/user-plus";
	import UsersIcon from "@lucide/svelte/icons/users";
	import FolderKanbanIcon from "@lucide/svelte/icons/folder-kanban";
	import MailIcon from "@lucide/svelte/icons/mail";

	let {
		currentTeam,
		inviteLimit = 5,
		projects = 0,
		pending = 0,
		slotsUsed = 0,
		checklist = {},
		activity = [],
	} = $props();

	const base = $derived(`/teams/${currentTeam.id}`);
	const canProjects = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
	const canMembers = $derived(currentTeam.isOwner || currentTeam.permissions.manage_members);
	const full = $derived(slotsUsed >= inviteLimit);
	const almostFull = $derived(!full && slotsUsed >= inviteLimit - 1);
	const pct = $derived(Math.min(100, Math.round((slotsUsed / inviteLimit) * 100)));
	const steps = $derived([
		{ done: checklist.project, label: "team.dashboard.checklist_project", href: `${base}/projects/create` },
		{ done: checklist.invite, label: "team.dashboard.checklist_invite", href: `${base}/settings/members` },
		{ done: checklist.rename, label: "team.dashboard.checklist_rename", href: `${base}/settings/general` },
	]);
	const doneCount = $derived(steps.filter((step) => step.done).length);

	function actionLabel(action) {
		return $t(`team.dashboard.activity_actions.${action}`, { default: action });
	}
</script>

<PageHeader title={currentTeam.name} description={$t("team.dashboard.subtitle")}>
	{#snippet actions()}
		{#if canMembers}
			<Button variant="outline" href={`${base}/settings/members`}>
				<UserPlusIcon />
				{$t("team.dashboard.invite_member")}
			</Button>
		{/if}
		{#if canProjects}
			<Button href={`${base}/projects/create`}>
				<PlusIcon />
				{$t("team.dashboard.new_project")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<div class="grid gap-4 md:grid-cols-3">
	<Card.Root>
		<Card.Header>
			<div class="flex items-center justify-between">
				<Card.Description>{$t("team.dashboard.members")}</Card.Description>
				<UsersIcon class="size-4 text-muted-foreground" />
			</div>
			<Card.Title class="text-3xl tabular-nums">{slotsUsed} / {inviteLimit}</Card.Title>
		</Card.Header>
		<Card.Content>
			<div class="h-2 w-full overflow-hidden rounded-full bg-muted">
				<div
					class="h-full rounded-full transition-all {full
						? 'bg-destructive'
						: almostFull
							? 'bg-amber-500'
							: 'bg-primary'}"
					style="width: {pct}%"
				></div>
			</div>
			{#if full}
				<p class="mt-2 text-sm text-destructive">{$t("team.dashboard.usage_full")}</p>
			{:else if almostFull}
				<p class="mt-2 text-sm text-amber-600 dark:text-amber-400">{$t("team.dashboard.usage_warn")}</p>
			{/if}
		</Card.Content>
	</Card.Root>

	<a href={`${base}/projects`} class="group block">
		<Card.Root class="h-full transition-colors group-hover:border-primary/40">
			<Card.Header>
				<div class="flex items-center justify-between">
					<Card.Description>{$t("team.dashboard.projects")}</Card.Description>
					<FolderKanbanIcon class="size-4 text-muted-foreground" />
				</div>
				<Card.Title class="text-3xl tabular-nums">{projects}</Card.Title>
			</Card.Header>
			<Card.Content>
				<span class="inline-flex items-center gap-1 text-sm text-muted-foreground group-hover:text-foreground">
					{$t("team.dashboard.view_projects")}
					<ChevronRightIcon class="size-4" />
				</span>
			</Card.Content>
		</Card.Root>
	</a>

	<a href={`${base}/settings/members`} class="group block">
		<Card.Root class="h-full transition-colors group-hover:border-primary/40">
			<Card.Header>
				<div class="flex items-center justify-between">
					<Card.Description>{$t("team.dashboard.pending")}</Card.Description>
					<MailIcon class="size-4 text-muted-foreground" />
				</div>
				<Card.Title class="text-3xl tabular-nums">{pending}</Card.Title>
			</Card.Header>
			<Card.Content>
				<span class="inline-flex items-center gap-1 text-sm text-muted-foreground group-hover:text-foreground">
					{$t("team.dashboard.view_members")}
					<ChevronRightIcon class="size-4" />
				</span>
			</Card.Content>
		</Card.Root>
	</a>
</div>

<div class="mt-6 grid gap-6 lg:grid-cols-3">
	<Card.Root class={doneCount < steps.length ? "lg:col-span-2" : "lg:col-span-3"}>
		<Card.Header>
			<Card.Title>{$t("team.dashboard.activity")}</Card.Title>
		</Card.Header>
		<Card.Content>
			{#if activity.length === 0}
				<p class="py-6 text-center text-sm text-muted-foreground">{$t("team.dashboard.activity_empty")}</p>
			{:else}
				<ul class="divide-y">
					{#each activity as entry (entry.id)}
						<li class="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0">
							<div class="min-w-0 text-sm">
								<span class="font-medium">
									{entry.actorName || $t("team.dashboard.activity_actions.someone")}
								</span>
								<span class="text-muted-foreground">{actionLabel(entry.action)}</span>
								{#if entry.subjectType === "project" && entry.subjectId && entry.action !== "project.delete"}
									<a class="ml-1 text-primary hover:underline" href={`${base}/projects/${entry.subjectId}`}>
										{$t("team.dashboard.activity_actions.open_project")}
									</a>
								{/if}
							</div>
							<time class="shrink-0 text-xs text-muted-foreground tabular-nums">{entry.createdAt}</time>
						</li>
					{/each}
				</ul>
			{/if}
		</Card.Content>
	</Card.Root>

	{#if doneCount < steps.length}
		<Card.Root class="self-start">
			<Card.Header>
				<Card.Title>{$t("team.dashboard.checklist_title")}</Card.Title>
				<Card.Description>{doneCount} / {steps.length}</Card.Description>
			</Card.Header>
			<Card.Content>
				<ul class="grid gap-1">
					{#each steps as step (step.label)}
						<li>
							<a class="-mx-2 flex items-center gap-3 rounded-md px-2 py-2 text-sm hover:bg-muted" href={step.href}>
								<span
									class="flex size-5 shrink-0 items-center justify-center rounded-full border {step.done
										? 'border-primary bg-primary text-primary-foreground'
										: 'border-input'}"
								>
									{#if step.done}
										<CheckIcon class="size-3" />
									{/if}
								</span>
								<span class="flex-1 {step.done ? 'text-muted-foreground line-through' : ''}">{$t(step.label)}</span>
								<ChevronRightIcon class="size-4 text-muted-foreground" />
							</a>
						</li>
					{/each}
				</ul>
			</Card.Content>
		</Card.Root>
	{/if}
</div>
