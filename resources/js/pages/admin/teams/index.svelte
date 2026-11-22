<script>
	import Frame from "@/components/app/frame.svelte";
	import PageHeader from "@/components/app/page-header.svelte";
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import * as Table from "@/components/ui/table";
	import SearchIcon from "@lucide/svelte/icons/search";

	let { teams, pagination, filters } = $props();

	// svelte-ignore state_referenced_locally
	let search = $state(filters.q);

	function apply(next = {}) {
		const params = { q: search, page: 1, ...next };
		if (!params.q) {
			delete params.q;
		}
		if (params.page === 1) {
			delete params.page;
		}
		router.get("/admin/teams", params, { preserveState: true, preserveScroll: true });
	}

	function onsubmit(event) {
		event.preventDefault();
		apply();
	}
</script>

<PageHeader title={$t("admin.teams.title")} description={$t("admin.teams.subtitle")} />

<Frame title={$t("admin.teams.list_title")} description={$t("admin.teams.total", { values: { total: pagination.total } })} flush>
	{#snippet toolbar()}
		<form {onsubmit} class="relative">
			<SearchIcon class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
			<Input
				type="search"
				name="q"
				placeholder={$t("admin.teams.search_placeholder")}
				aria-label={$t("admin.teams.search")}
				bind:value={search}
				class="h-8 w-56 pl-8 text-xs"
			/>
		</form>
	{/snippet}
	<div>
		{#if teams.length === 0}
			<p class="px-4 py-10 text-sm text-muted-foreground">{$t("admin.teams.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
						<Table.Head>{$t("admin.teams.column_team")}</Table.Head>
						<Table.Head>{$t("admin.teams.column_owner")}</Table.Head>
						<Table.Head>{$t("admin.teams.column_members")}</Table.Head>
						<Table.Head>{$t("admin.teams.column_projects")}</Table.Head>
						<Table.Head>{$t("admin.teams.column_created")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each teams as team (team.id)}
						<Table.Row>
							<Table.Cell>
								<a class="font-medium hover:underline" href={`/admin/teams/${team.id}`}>{team.name}</a>
							</Table.Cell>
							<Table.Cell>
								<a class="text-muted-foreground hover:underline" href={`/admin/users/${team.ownerId}`}>{team.ownerName}</a>
							</Table.Cell>
							<Table.Cell class="tabular-nums">{team.members}</Table.Cell>
							<Table.Cell class="tabular-nums">{team.projects}</Table.Cell>
							<Table.Cell class="text-muted-foreground">{team.createdAt}</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</div>
	{#snippet footer()}
	<div class="flex w-full flex-wrap items-center justify-between gap-2">
		<p class="text-sm text-muted-foreground">
			{$t("admin.teams.total", { values: { total: pagination.total } })}
		</p>
		<div class="flex items-center gap-2">
			<Button
				variant="outline"
				size="sm"
				disabled={pagination.page <= 1}
				onclick={() => apply({ page: pagination.page - 1 })}
			>
				{$t("admin.users.prev")}
			</Button>
			<span class="text-sm text-muted-foreground">
				{$t("admin.users.page_of", { values: { page: pagination.page, last: pagination.lastPage } })}
			</span>
			<Button
				variant="outline"
				size="sm"
				disabled={pagination.page >= pagination.lastPage}
				onclick={() => apply({ page: pagination.page + 1 })}
			>
				{$t("admin.users.next")}
			</Button>
		</div>
	</div>
	{/snippet}
</Frame>
