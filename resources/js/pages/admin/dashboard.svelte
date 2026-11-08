<script>
	import { t } from "svelte-i18n";
	import * as Card from "@/components/ui/card";
	import { Badge } from "@/components/ui/badge";
	import * as Table from "@/components/ui/table";

	let { auth, stats = {}, signups = [], recentSignups = [], recentActivity = [], status = {} } = $props();

	const max = $derived(Math.max(1, ...signups.map((row) => row.count)));
	const deltaNew = $derived(stats.newUsersDelta === null && stats.newUsers > 0);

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

<div>
	<h1 class="text-2xl font-semibold">{$t("admin.dashboard.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">
		{$t("admin.dashboard.welcome", { values: { name: auth.admin.name } })}
	</p>
</div>

<div class="mt-6 flex flex-wrap items-center gap-2 text-sm">
	<span class="text-muted-foreground">{$t("admin.dashboard.status_title")}:</span>
	<Badge variant={status.maintenance ? "destructive" : "secondary"}>
		{$t("admin.dashboard.status_maintenance")}
		{status.maintenance ? $t("admin.dashboard.status_on") : $t("admin.dashboard.status_off")}
	</Badge>
	<Badge variant="secondary">
		{$t("admin.dashboard.status_signup")}
		{status.signup ? $t("admin.dashboard.status_on") : $t("admin.dashboard.status_off")}
	</Badge>
	<Badge variant="secondary">{$t("admin.dashboard.status_logs", { values: { size: formatSize(status.logSize) } })}</Badge>
	<Badge variant="secondary">{$t("admin.dashboard.status_version", { values: { version: status.version } })}</Badge>
</div>

<div class="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("admin.dashboard.total_users")}</Card.Description>
			<Card.Title class="text-3xl">{stats.totalUsers}</Card.Title>
		</Card.Header>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("admin.dashboard.new_users")}</Card.Description>
			<Card.Title class="flex items-center gap-2 text-3xl">
				{stats.newUsers}
				{#if deltaNew}
					<Badge variant="secondary">{$t("admin.dashboard.delta_new")}</Badge>
				{:else if stats.newUsersDelta !== null && stats.newUsersDelta !== undefined}
					<Badge variant={stats.newUsersDelta >= 0 ? "secondary" : "destructive"}>
						{stats.newUsersDelta > 0 ? "+" : ""}{stats.newUsersDelta}%
					</Badge>
				{/if}
			</Card.Title>
		</Card.Header>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("admin.dashboard.total_teams")}</Card.Description>
			<Card.Title class="text-3xl">{stats.totalTeams}</Card.Title>
		</Card.Header>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("admin.dashboard.total_projects")}</Card.Description>
			<Card.Title class="text-3xl">{stats.totalProjects}</Card.Title>
		</Card.Header>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Description>{$t("admin.dashboard.suspended_users")}</Card.Description>
			<Card.Title class="text-3xl">{stats.suspendedUsers}</Card.Title>
		</Card.Header>
	</Card.Root>
</div>

<Card.Root class="mt-6">
	<Card.Header>
		<Card.Title>{$t("admin.dashboard.chart_title")}</Card.Title>
	</Card.Header>
	<Card.Content>
		{#if signups.some((row) => row.count > 0)}
			<div class="flex h-40 items-end gap-px">
				{#each signups as row (row.day)}
					<div
						class="flex-1 rounded-t bg-primary"
						style="height: {Math.max(4, Math.round((row.count / max) * 100))}%"
						title={$t("admin.dashboard.chart_tooltip", { values: { day: row.day, count: row.count } })}
					></div>
				{/each}
			</div>
			<div class="mt-2 flex justify-between text-xs text-muted-foreground">
				<span>{signups[0].day}</span>
				<span>{signups[signups.length - 1].day}</span>
			</div>
		{:else}
			<p class="text-sm text-muted-foreground">{$t("admin.dashboard.chart_empty")}</p>
		{/if}
	</Card.Content>
</Card.Root>

<div class="mt-6 grid gap-4 lg:grid-cols-2">
	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("admin.dashboard.recent_signups_title")}</Card.Title>
		</Card.Header>
		<Card.Content>
			{#if recentSignups.length === 0}
				<p class="text-sm text-muted-foreground">{$t("admin.dashboard.recent_signups_empty")}</p>
			{:else}
				<Table.Root>
					<Table.Body>
						{#each recentSignups as user (user.id)}
							<Table.Row>
								<Table.Cell>
									<a class="font-medium hover:underline" href={`/admin/users/${user.id}`}>
										{user.name || user.email}
									</a>
									<div class="text-xs text-muted-foreground">{user.email}</div>
								</Table.Cell>
								<Table.Cell class="text-right text-muted-foreground">{user.createdAt}</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			{/if}
		</Card.Content>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<div class="flex items-center justify-between">
				<Card.Title>{$t("admin.dashboard.recent_activity_title")}</Card.Title>
				<a href="/admin/activity-logs" class="text-sm text-primary hover:underline">
					{$t("admin.dashboard.recent_activity_all")}
				</a>
			</div>
		</Card.Header>
		<Card.Content>
			{#if recentActivity.length === 0}
				<p class="text-sm text-muted-foreground">{$t("admin.dashboard.recent_activity_empty")}</p>
			{:else}
				<Table.Root>
					<Table.Body>
						{#each recentActivity as entry (entry.id)}
							<Table.Row>
								<Table.Cell>
									<code class="text-xs">{entry.action}</code>
									{#if entry.actorName}
										<div class="text-xs text-muted-foreground">{entry.actorName}</div>
									{/if}
								</Table.Cell>
								<Table.Cell class="text-right text-muted-foreground">{entry.createdAt}</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			{/if}
		</Card.Content>
	</Card.Root>
</div>
