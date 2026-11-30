<script>
	import { t, locale } from "svelte-i18n";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import PageHeader from "@/components/app/page-header.svelte";
	import Frame from "@/components/app/frame.svelte";
	import KpiCard from "@/components/app/kpi-card.svelte";
	import TrendBadge from "@/components/app/trend-badge.svelte";
	import TimeSeriesChart from "@/components/app/charts/time-series-chart.svelte";
	import { activityLabel } from "@/lib/activity";
	import { total, window, peak, weekTrend } from "@/lib/series";
	import ActivityIcon from "@lucide/svelte/icons/activity";
	import FolderKanbanIcon from "@lucide/svelte/icons/folder-kanban";
	import UsersIcon from "@lucide/svelte/icons/users";
	import ListChecksIcon from "@lucide/svelte/icons/list-checks";
	import CheckIcon from "@lucide/svelte/icons/check";
	import PlusIcon from "@lucide/svelte/icons/plus";
	import UserPlusIcon from "@lucide/svelte/icons/user-plus";

	let {
		currentTeam,
		inviteLimit = 5,
		projects = 0,
		pending = 0,
		slotsUsed = 0,
		checklist = {},
		activity = [],
		activitySeries = [],
		projectSeries = [],
		memberList = [],
		recentProjects = [],
	} = $props();

	const base = $derived(`/teams/${currentTeam.id}`);
	const canProjects = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);
	const canMembers = $derived(currentTeam.isOwner || currentTeam.permissions.manage_members);
	const fmt = $derived(new Intl.NumberFormat($locale ?? "en"));
	const dayFmt = $derived(new Intl.DateTimeFormat($locale ?? "en", { day: "numeric", month: "short", timeZone: "UTC" }));

	const events = $derived(total(activitySeries));
	const thisWeek = $derived(window(activitySeries, 7));
	const trend = $derived(weekTrend(activitySeries));
	const busiest = $derived(peak(activitySeries));
	const today = $derived(activitySeries.at(-1)?.count ?? 0);
	const newProjects = $derived(total(projectSeries));

	const full = $derived(slotsUsed >= inviteLimit);
	const almostFull = $derived(!full && slotsUsed >= inviteLimit - 1);
	const seatsLeft = $derived(Math.max(0, inviteLimit - slotsUsed));

	const steps = $derived([
		{ done: checklist.project, label: "team.dashboard.checklist_project", href: `/htmx${base}/projects/create` },
		{ done: checklist.invite, label: "team.dashboard.checklist_invite", href: `${base}/settings/members` },
		{ done: checklist.rename, label: "team.dashboard.checklist_rename", href: `${base}/settings/general` },
	]);
	const doneCount = $derived(steps.filter((step) => step.done).length);

	const shortDay = (day) => dayFmt.format(new Date(`${day}T00:00:00Z`));
</script>

<PageHeader title={currentTeam.name} description={$t("team.dashboard.subtitle")}>
	{#snippet actions()}
		{#if canMembers}
			<Button variant="outline" size="sm" href={`${base}/settings/members`}>
				<UserPlusIcon />
				{$t("team.dashboard.invite_member")}
			</Button>
		{/if}
		{#if canProjects}
			<Button size="sm" href={`/htmx${base}/projects/create`}>
				<PlusIcon />
				{$t("team.dashboard.new_project")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
	<KpiCard
		icon={ActivityIcon}
		title={$t("team.dashboard.kpi_activity")}
		description={$t("team.dashboard.kpi_activity_desc")}
		value={events}
		badge={trend}
		caption={$t("team.dashboard.kpi_activity_caption", { values: { count: fmt.format(thisWeek) } })}
		series={activitySeries}
		kind="area"
		color="var(--color-chart-1)"
		footer={[
			{ label: $t("app.chart.today"), value: today },
			{ label: $t("team.dashboard.peak"), value: busiest?.count ?? 0 },
		]}
	/>
	<KpiCard
		icon={FolderKanbanIcon}
		title={$t("team.dashboard.projects")}
		description={$t("team.dashboard.kpi_projects_desc")}
		value={projects}
		badge={newProjects ? { tone: "success", direction: "up", text: `+${newProjects}` } : null}
		caption={$t("team.dashboard.kpi_projects_caption", { values: { count: newProjects } })}
		series={projectSeries}
		kind="bars"
		color="var(--color-chart-2)"
		footer={[
			{ label: $t("team.dashboard.latest"), value: recentProjects[0]?.name ?? "—" },
			{ label: $t("team.dashboard.total"), value: projects },
		]}
		menu={[
			{ label: $t("team.dashboard.view_projects"), href: `/htmx${base}/projects` },
			...(canProjects ? [{ label: $t("team.dashboard.new_project"), href: `/htmx${base}/projects/create` }] : []),
		]}
	/>
	<KpiCard
		icon={UsersIcon}
		title={$t("team.dashboard.kpi_seats")}
		description={$t("team.dashboard.kpi_seats_desc")}
		value={`${slotsUsed} / ${inviteLimit}`}
		badge={full
			? { tone: "danger", direction: "flat", text: $t("team.dashboard.full") }
			: { tone: almostFull ? "warning" : "success", direction: "flat", text: $t("team.dashboard.seats_left", { values: { count: seatsLeft } }) }}
		caption={full ? $t("team.dashboard.usage_full_short") : $t("team.dashboard.slots_hint", { values: { used: slotsUsed, limit: inviteLimit } })}
		footer={[
			{ label: $t("team.dashboard.members_label"), value: memberList.length },
			{ label: $t("team.dashboard.pending"), value: pending },
		]}
		menu={[{ label: $t("team.dashboard.view_members"), href: `${base}/settings/members` }]}
	>
		<div class="mt-3 flex flex-col gap-2">
			<div class="h-2 w-full overflow-hidden rounded-full bg-muted">
				<div
					class="h-full rounded-full {full ? 'bg-destructive' : almostFull ? 'bg-warning' : 'bg-success'}"
					style="width: {Math.min(100, (slotsUsed / inviteLimit) * 100)}%"
				></div>
			</div>
			<div class="flex justify-between text-xs text-muted-foreground tabular-nums">
				{#each Array.from({ length: inviteLimit + 1 }, (_, i) => i) as tick (tick)}
					<span class={tick === slotsUsed ? "font-medium text-foreground" : ""}>{tick}</span>
				{/each}
			</div>
		</div>
	</KpiCard>
</div>

<div class="grid items-start gap-4 xl:grid-cols-3">
	<div class="grid gap-4 xl:col-span-2">
		<Frame title={$t("team.dashboard.activity_chart_title")} description={$t("team.dashboard.activity_chart_subtitle")} flush>
			<div class="grid grid-cols-2 gap-px border-b bg-border lg:grid-cols-4">
				<div class="flex flex-col gap-1 bg-card px-4 py-3">
					<span class="text-xs text-muted-foreground">{$t("team.dashboard.band_events")}</span>
					<span class="text-xl font-semibold tabular-nums">{fmt.format(events)}</span>
				</div>
				<div class="flex flex-col gap-1 bg-card px-4 py-3">
					<span class="text-xs text-muted-foreground">{$t("app.chart.this_week")}</span>
					<span class="flex items-center gap-2">
						<span class="text-xl font-semibold tabular-nums">{fmt.format(thisWeek)}</span>
						{#if trend}
							<TrendBadge tone={trend.tone} direction={trend.direction}>{trend.text}</TrendBadge>
						{/if}
					</span>
				</div>
				<div class="flex flex-col gap-1 bg-card px-4 py-3">
					<span class="text-xs text-muted-foreground">{$t("team.dashboard.band_busiest")}</span>
					<span class="text-xl font-semibold tabular-nums">{busiest && busiest.count ? shortDay(busiest.day) : "—"}</span>
				</div>
				<div class="flex flex-col gap-1 bg-card px-4 py-3">
					<span class="text-xs text-muted-foreground">{$t("team.dashboard.band_average")}</span>
					<span class="text-xl font-semibold tabular-nums">{(events / Math.max(1, activitySeries.length)).toFixed(1)}</span>
				</div>
			</div>
			<div class="p-4">
				<TimeSeriesChart data={activitySeries} kind="area" height={260} color="var(--color-chart-1)" label={$t("team.dashboard.activity_chart_title")} />
			</div>
		</Frame>

		<Frame title={$t("team.dashboard.recent_projects")} description={$t("team.dashboard.recent_projects_desc")} flush>
			{#snippet actions()}
				<Button variant="outline" size="xs" href={`/htmx${base}/projects`}>{$t("team.dashboard.view_all")}</Button>
			{/snippet}
			{#if recentProjects.length === 0}
				<div class="flex items-center justify-between gap-4 px-4 py-6 text-sm text-muted-foreground">
					{$t("team.dashboard.recent_projects_empty")}
					{#if canProjects}
						<Button size="sm" variant="outline" href={`/htmx${base}/projects/create`}>{$t("team.dashboard.new_project")}</Button>
					{/if}
				</div>
			{:else}
				<table class="w-full text-sm">
					<thead>
						<tr class="border-b text-left text-xs text-muted-foreground">
							<th class="px-4 py-2 font-medium">{$t("project.name")}</th>
							<th class="hidden px-4 py-2 font-medium md:table-cell">{$t("project.description")}</th>
							<th class="px-4 py-2 text-right font-medium">{$t("project.column_updated")}</th>
						</tr>
					</thead>
					<tbody>
						{#each recentProjects as project (project.id)}
							<tr class="border-b last:border-0 hover:bg-muted/40">
								<td class="px-4 py-2.5 font-medium whitespace-nowrap">
									<a href={`/htmx${base}/projects/${project.id}`} class="hover:underline">{project.name}</a>
								</td>
								<td class="hidden w-full max-w-0 truncate px-4 py-2.5 text-muted-foreground md:table-cell">{project.description || "—"}</td>
								<td class="px-4 py-2.5 text-right whitespace-nowrap text-muted-foreground tabular-nums">{project.updatedAt}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</Frame>
	</div>
	<div class="grid gap-4">
		<Frame title={$t("team.dashboard.members_title")} description={$t("team.dashboard.members_desc", { values: { count: memberList.length } })} flush>
			{#snippet actions()}
				<Button variant="outline" size="xs" href={`${base}/settings/members`}>{$t("team.dashboard.manage")}</Button>
			{/snippet}
			<ul>
				{#each memberList as member (member.id)}
					<li class="flex items-center gap-3 border-b px-4 py-2.5 last:border-0">
						<span class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-xs font-semibold ring-1 ring-border">
							{(member.name || member.email).charAt(0).toUpperCase()}
						</span>
						<span class="grid min-w-0 flex-1 leading-tight">
							<span class="truncate text-sm font-medium">{member.name || member.email}</span>
							<span class="truncate text-xs text-muted-foreground">{member.email}</span>
						</span>
						<Badge variant={member.isOwner ? "secondary" : "outline"}>{$t(`team.roles.${member.role}`)}</Badge>
					</li>
				{/each}
			</ul>
		</Frame>

		{#if doneCount < steps.length}
			<Frame icon={ListChecksIcon} title={$t("team.dashboard.checklist_title")} description={`${doneCount} / ${steps.length}`}>
				<div class="flex flex-col gap-3">
					<div class="h-2 w-full overflow-hidden rounded-full bg-muted">
						<div class="h-full rounded-full bg-success" style="width: {(doneCount / steps.length) * 100}%"></div>
					</div>
					<ul class="grid gap-1">
						{#each steps as step (step.label)}
							<li>
								<a href={step.href} class="-mx-2 flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm hover:bg-muted">
									<span
										class="flex size-4 shrink-0 items-center justify-center rounded-full border {step.done
											? 'border-success bg-success text-background'
											: 'border-muted-foreground/40'}"
									>
										{#if step.done}
											<CheckIcon class="size-2.5" />
										{/if}
									</span>
									<span class={step.done ? "text-muted-foreground line-through" : ""}>{$t(step.label)}</span>
								</a>
							</li>
						{/each}
					</ul>
				</div>
			</Frame>
		{/if}

		<Frame title={$t("team.dashboard.activity")} description={$t("team.dashboard.recent_activity")} flush>
			{#snippet actions()}
				<Button size="sm" variant="outline" href={`${base}/activity`}>{$t("team.activity.view_all")}</Button>
			{/snippet}
			{#if activity.length === 0}
				<p class="px-4 py-6 text-sm text-muted-foreground">{$t("team.dashboard.activity_empty")}</p>
			{:else}
				<ul>
					{#each activity as entry (entry.id)}
						<li class="flex items-baseline justify-between gap-3 border-b px-4 py-2.5 text-sm last:border-0">
							<p class="min-w-0 truncate">
								<span class="font-medium">{entry.actorName || $t("team.dashboard.someone")}</span>
								<span class="text-muted-foreground">{activityLabel($t, entry.action)}</span>
							</p>
							<time class="shrink-0 text-xs text-muted-foreground tabular-nums">{entry.createdAt.slice(5)}</time>
						</li>
					{/each}
				</ul>
			{/if}
		</Frame>
	</div>
</div>
