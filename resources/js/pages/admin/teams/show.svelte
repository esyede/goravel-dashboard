<script>
	import Frame from "@/components/app/frame.svelte";
	import PageHeader from "@/components/app/page-header.svelte";
	import { t } from "svelte-i18n";
	import { Badge } from "@/components/ui/badge";
	import * as Table from "@/components/ui/table";

	let { team, members = [], projects = [] } = $props();
</script>

<PageHeader
	title={team.name}
	description={$t("admin.teams.show_subtitle", { values: { owner: team.ownerName } })}
	breadcrumbs={[{ label: $t("admin.teams.title"), href: "/admin/teams" }, { label: team.name }]}
>
	{#snippet actions()}
		<div class="flex items-center gap-2 text-sm text-muted-foreground">
			{#if team.pendingInvites > 0}
				<Badge variant="secondary">
					{$t("admin.teams.pending", { values: { count: team.pendingInvites } })}
				</Badge>
			{/if}
			<span>{$t("admin.teams.created")}: {team.createdAt}</span>
		</div>
	{/snippet}
</PageHeader>

<div class="grid gap-4">
	<Frame title={$t("admin.teams.members_title")} description={$t("admin.teams.members_desc")} flush>
		<Table.Root>
			<Table.Header>
				<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
					<Table.Head>{$t("admin.teams.column_member")}</Table.Head>
					<Table.Head>{$t("team.members.role")}</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each members as member (member.userId)}
					<Table.Row>
						<Table.Cell>
							<div>
								<a class="font-medium hover:underline" href={`/admin/users/${member.userId}`}>
									{member.name || member.email}
								</a>
								<div class="text-xs text-muted-foreground">{member.email}</div>
							</div>
						</Table.Cell>
						<Table.Cell>
							<Badge variant={member.role === "owner" ? "default" : "secondary"}>
								{$t(`team.roles.${member.role}`)}
							</Badge>
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	</Frame>

	<Frame title={$t("admin.teams.projects_title")} description={$t("admin.teams.projects_desc")} flush>
		{#if projects.length === 0}
			<p class="px-4 py-10 text-sm text-muted-foreground">{$t("admin.teams.projects_empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
						<Table.Head>{$t("project.name")}</Table.Head>
						<Table.Head>{$t("project.description")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each projects as project (project.id)}
						<Table.Row>
							<Table.Cell class="font-medium">{project.name}</Table.Cell>
							<Table.Cell class="text-muted-foreground">{project.description || "—"}</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Frame>
</div>
