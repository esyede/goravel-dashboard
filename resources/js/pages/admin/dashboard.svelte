<script>
	import { t, locale } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import PageHeader from "@/components/app/page-header.svelte";
	import Frame from "@/components/app/frame.svelte";
	import KpiCard from "@/components/app/kpi-card.svelte";
	import TrendBadge from "@/components/app/trend-badge.svelte";
	import TimeSeriesChart from "@/components/app/charts/time-series-chart.svelte";
	import { activityLabel } from "@/lib/activity";
	import { total, window, peak, weekTrend } from "@/lib/series";
	import UsersIcon from "@lucide/svelte/icons/users";
	import Building2Icon from "@lucide/svelte/icons/building-2";
	import FolderKanbanIcon from "@lucide/svelte/icons/folder-kanban";
	import ActivityIcon from "@lucide/svelte/icons/activity";
	import ServerIcon from "@lucide/svelte/icons/server";

	let {
		auth,
		stats = {},
		signups = [],
		trends = { teams: [], projects: [], activity: [] },
		topTeams = [],
		recentSignups = [],
		recentActivity = [],
		status = {},
	} = $props();

	const fmt = $derived(new Intl.NumberFormat($locale ?? "en"));
	const dayFmt = $derived(new Intl.DateTimeFormat($locale ?? "en", { day: "numeric", month: "short", timeZone: "UTC" }));

	// trends.* are bare counts aligned with the signups days.
	const asSeries = (counts) => signups.map((d, i) => ({ day: d.day, count: counts?.[i] ?? 0 }));
	const teamSeries = $derived(asSeries(trends.teams));
	const projectSeries = $derived(asSeries(trends.projects));
	const activitySeries = $derived(asSeries(trends.activity));

	const signupsWeek = $derived(window(signups, 7));
	const signupTrend = $derived(weekTrend(signups));
	const busiest = $derived(peak(signups));
	const maxTeamProjects = $derived(Math.max(1, ...topTeams.map((team) => team.projects)));

	const newUsersBadge = $derived(
		stats.newUsersDelta === null || stats.newUsersDelta === undefined
			? stats.newUsers > 0
				? { tone: "success", direction: "up", text: `+${stats.newUsers}` }
				: null
			: {
					tone: stats.newUsersDelta >= 0 ? "success" : "warning",
					direction: stats.newUsersDelta > 0 ? "up" : stats.newUsersDelta < 0 ? "down" : "flat",
					text: `${stats.newUsersDelta > 0 ? "+" : ""}${stats.newUsersDelta}%`,
				},
	);
	const plus = (series) => {
		const n = total(series);
		return n ? { tone: "success", direction: "up", text: `+${n}` } : null;
	};

	function formatSize(bytes) {
		if (bytes >= 1024 * 1024) {
			return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
		}
		if (bytes >= 1024) {
			return `${(bytes / 1024).toFixed(1)} KB`;
		}
		return `${bytes || 0} B`;
	}
</script>

<PageHeader title={$t("admin.dashboard.title")} description={$t("admin.dashboard.welcome", { values: { name: auth.admin.name } })} />

<div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
	<KpiCard
		icon={UsersIcon}
		title={$t("admin.dashboard.total_users")}
		description={$t("admin.dashboard.kpi_vs_previous")}
		value={stats.totalUsers}
		badge={newUsersBadge}
		caption={$t("admin.dashboard.kpi_new_caption", { values: { count: fmt.format(stats.newUsers ?? 0) } })}
		series={signups}
		kind="bars"
		color="var(--color-chart-2)"
		footer={[
			{ label: $t("admin.dashboard.new_users"), value: stats.newUsers ?? 0 },
			{ label: $t("admin.dashboard.suspended_short"), value: stats.suspendedUsers ?? 0 },
		]}
		menu={[
			{ label: $t("admin.dashboard.view_users"), href: "/admin/users" },
			{ label: $t("admin.dashboard.view_suspended"), href: "/admin/users?status=suspended" },
		]}
	/>
	<KpiCard
		icon={Building2Icon}
		title={$t("admin.dashboard.total_teams")}
		description={$t("admin.dashboard.kpi_30_days")}
		value={stats.totalTeams}
		badge={plus(teamSeries)}
		caption={$t("admin.dashboard.added_30d", { values: { count: total(teamSeries) } })}
		series={teamSeries}
		kind="bars"
		color="var(--color-chart-3)"
		footer={[
			{ label: $t("admin.dashboard.largest"), value: topTeams[0]?.name ?? "—" },
			{ label: $t("admin.dashboard.column_members"), value: topTeams[0]?.members ?? 0 },
		]}
	/>
	<KpiCard
		icon={FolderKanbanIcon}
		title={$t("admin.dashboard.total_projects")}
		description={$t("admin.dashboard.kpi_30_days")}
		value={stats.totalProjects}
		badge={plus(projectSeries)}
		caption={$t("admin.dashboard.added_30d", { values: { count: total(projectSeries) } })}
		series={projectSeries}
		kind="bars"
		color="var(--color-chart-4)"
		footer={[
			{ label: $t("admin.dashboard.per_team"), value: stats.totalTeams ? (stats.totalProjects / stats.totalTeams).toFixed(1) : "0" },
			{ label: $t("admin.dashboard.column_teams"), value: stats.totalTeams ?? 0 },
		]}
	/>
	<KpiCard
		icon={ActivityIcon}
		title={$t("admin.dashboard.kpi_activity")}
		description={$t("admin.dashboard.kpi_activity_desc")}
		value={total(activitySeries)}
		badge={weekTrend(activitySeries)}
		caption={$t("admin.dashboard.kpi_activity_caption", { values: { count: fmt.format(window(activitySeries, 7)) } })}
		series={activitySeries}
		kind="area"
		color="var(--color-chart-1)"
		footer={[
			{ label: $t("app.chart.today"), value: activitySeries.at(-1)?.count ?? 0 },
			{ label: $t("admin.dashboard.peak"), value: peak(activitySeries)?.count ?? 0 },
		]}
		menu={[{ label: $t("admin.dashboard.recent_activity_all"), href: "/admin/activity-logs" }]}
	/>
</div>

<div class="grid items-start gap-4 xl:grid-cols-3">
	<Frame class="xl:col-span-2" title={$t("admin.dashboard.chart_title")} description={$t("admin.dashboard.chart_subtitle")} flush>
		{#snippet actions()}
			<Button variant="outline" size="xs" href="/admin/users">{$t("admin.dashboard.view_users")}</Button>
		{/snippet}
		<div class="grid grid-cols-2 gap-px border-b bg-border lg:grid-cols-4">
			<div class="flex flex-col gap-1 bg-card px-4 py-3">
				<span class="text-xs text-muted-foreground">{$t("admin.dashboard.band_signups")}</span>
				<span class="text-xl font-semibold tabular-nums">{fmt.format(total(signups))}</span>
			</div>
			<div class="flex flex-col gap-1 bg-card px-4 py-3">
				<span class="text-xs text-muted-foreground">{$t("app.chart.this_week")}</span>
				<span class="flex items-center gap-2">
					<span class="text-xl font-semibold tabular-nums">{fmt.format(signupsWeek)}</span>
					{#if signupTrend}
						<TrendBadge tone={signupTrend.tone} direction={signupTrend.direction}>{signupTrend.text}</TrendBadge>
					{/if}
				</span>
			</div>
			<div class="flex flex-col gap-1 bg-card px-4 py-3">
				<span class="text-xs text-muted-foreground">{$t("admin.dashboard.band_busiest")}</span>
				<span class="text-xl font-semibold tabular-nums">
					{busiest && busiest.count ? dayFmt.format(new Date(`${busiest.day}T00:00:00Z`)) : "—"}
				</span>
			</div>
			<div class="flex flex-col gap-1 bg-card px-4 py-3">
				<span class="text-xs text-muted-foreground">{$t("admin.dashboard.status_signup")}</span>
				<span class="text-xl font-semibold">{status.signup ? $t("admin.dashboard.status_open") : $t("admin.dashboard.status_closed")}</span>
			</div>
		</div>
		<div class="p-4">
			<TimeSeriesChart data={signups} kind="column" height={260} color="var(--color-chart-2)" label={$t("admin.dashboard.chart_title")} />
		</div>
	</Frame>

	<div class="grid gap-4">
		<Frame icon={ServerIcon} title={$t("admin.dashboard.system_title")} description={$t("admin.dashboard.system_desc")} flush>
			<dl class="text-sm">
				<div class="flex items-center justify-between gap-3 border-b px-4 py-2.5">
					<dt class="text-muted-foreground">{$t("admin.dashboard.status_maintenance")}</dt>
					<dd>
						<TrendBadge tone={status.maintenance ? "warning" : "success"} direction="flat">
							{status.maintenance ? $t("admin.dashboard.status_on") : $t("admin.dashboard.status_off")}
						</TrendBadge>
					</dd>
				</div>
				<div class="flex items-center justify-between gap-3 border-b px-4 py-2.5">
					<dt class="text-muted-foreground">{$t("admin.dashboard.status_signup")}</dt>
					<dd>
						<TrendBadge tone={status.signup ? "success" : "warning"} direction="flat">
							{status.signup ? $t("admin.dashboard.status_open") : $t("admin.dashboard.status_closed")}
						</TrendBadge>
					</dd>
				</div>
				<div class="flex items-center justify-between gap-3 border-b px-4 py-2.5">
					<dt class="text-muted-foreground">{$t("admin.dashboard.status_logs_label")}</dt>
					<dd><a href="/admin/logs" class="font-medium tabular-nums hover:underline">{formatSize(status.logSize)}</a></dd>
				</div>
				<div class="flex items-center justify-between gap-3 px-4 py-2.5">
					<dt class="text-muted-foreground">{$t("admin.dashboard.status_version_label")}</dt>
					<dd class="font-mono text-xs">{status.version}</dd>
				</div>
			</dl>
		</Frame>

		<Frame title={$t("admin.dashboard.top_teams_title")} description={$t("admin.dashboard.top_teams_subtitle")}>
			{#if topTeams.length === 0}
				<p class="text-sm text-muted-foreground">{$t("admin.dashboard.top_teams_empty")}</p>
			{:else}
				<ul class="grid gap-3">
					{#each topTeams as team (team.id)}
						<li class="grid grid-cols-[minmax(0,1fr)_6rem_2rem] items-center gap-3 text-sm">
							<a href={`/admin/teams/${team.id}`} class="truncate hover:underline">{team.name}</a>
							<span class="h-1.5 rounded-full bg-muted">
								<span class="block h-full rounded-full bg-chart-4" style="width: {(team.projects / maxTeamProjects) * 100}%"></span>
							</span>
							<span class="text-right tabular-nums">{team.projects}</span>
						</li>
					{/each}
				</ul>
			{/if}
		</Frame>
	</div>
</div>

<div class="grid items-start gap-4 xl:grid-cols-2">
	<Frame title={$t("admin.dashboard.recent_signups_title")} description={$t("admin.dashboard.recent_signups_desc")} flush>
		{#snippet actions()}
			<Button variant="outline" size="xs" href="/admin/users">{$t("admin.dashboard.view_users")}</Button>
		{/snippet}
		{#if recentSignups.length === 0}
			<p class="px-4 py-6 text-sm text-muted-foreground">{$t("admin.dashboard.recent_signups_empty")}</p>
		{:else}
			<ul>
				{#each recentSignups as user (user.id)}
					<li class="border-b last:border-0">
						<a href={`/admin/users/${user.id}`} class="flex items-center gap-3 px-4 py-2.5 hover:bg-muted/40">
							<span class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-xs font-semibold ring-1 ring-border">
								{(user.name || user.email).charAt(0).toUpperCase()}
							</span>
							<span class="grid min-w-0 flex-1 leading-tight">
								<span class="truncate text-sm font-medium">{user.name || user.email}</span>
								<span class="truncate text-xs text-muted-foreground">{user.email}</span>
							</span>
							<time class="shrink-0 text-xs text-muted-foreground tabular-nums">{user.createdAt}</time>
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	</Frame>

	<Frame title={$t("admin.dashboard.recent_activity_title")} description={$t("admin.dashboard.recent_activity_desc")} flush>
		{#snippet actions()}
			<Button variant="outline" size="xs" href="/admin/activity-logs">{$t("admin.dashboard.recent_activity_all")}</Button>
		{/snippet}
		{#if recentActivity.length === 0}
			<p class="px-4 py-6 text-sm text-muted-foreground">{$t("admin.dashboard.recent_activity_empty")}</p>
		{:else}
			<ul>
				{#each recentActivity as entry (entry.id)}
					<li class="flex items-center justify-between gap-3 border-b px-4 py-2.5 text-sm last:border-0">
						<div class="min-w-0">
							<p class="truncate">
								<span class="font-medium">
									{entry.actorName || (entry.actorType === "system" ? $t("admin.dashboard.system") : $t("admin.dashboard.someone"))}
								</span>
								<span class="text-muted-foreground">{activityLabel($t, entry.action)}</span>
							</p>
							<p class="truncate font-mono text-[11px] text-muted-foreground">{entry.action}</p>
						</div>
						<time class="shrink-0 text-xs text-muted-foreground tabular-nums">{entry.createdAt}</time>
					</li>
				{/each}
			</ul>
		{/if}
	</Frame>
</div>
