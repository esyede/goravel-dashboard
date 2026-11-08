<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Badge } from "@/components/ui/badge";
	import { Input } from "@/components/ui/input";
	import * as Card from "@/components/ui/card";
	import * as Table from "@/components/ui/table";
	import * as Avatar from "@/components/ui/avatar";
	import * as Select from "@/components/ui/select";
	import UserIcon from "@lucide/svelte/icons/user";
	import DownloadIcon from "@lucide/svelte/icons/download";

	let { users, pagination, filters } = $props();

	// svelte-ignore state_referenced_locally
	let search = $state(filters.q);

	const statuses = ["all", "active", "suspended"];

	function apply(next = {}) {
		const params = { q: search, status: filters.status, page: 1, ...next };
		if (!params.q) {
			delete params.q;
		}
		if (params.status === "all") {
			delete params.status;
		}
		if (params.page === 1) {
			delete params.page;
		}
		router.get("/admin/users", params, { preserveState: true, preserveScroll: true });
	}

	function onsubmit(event) {
		event.preventDefault();
		apply();
	}

	function exportHref() {
		const params = new URLSearchParams();
		if (filters.q) {
			params.set("q", filters.q);
		}
		if (filters.status !== "all") {
			params.set("status", filters.status);
		}
		const query = params.toString();

		return query ? `/admin/users/export?${query}` : "/admin/users/export";
	}
</script>

<div>
	<h1 class="text-2xl font-semibold">{$t("admin.users.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("admin.users.subtitle")}</p>
</div>

<Card.Root class="mt-6">
	<Card.Header>
		<div class="flex flex-wrap items-center gap-2">
			<form {onsubmit} class="flex items-center gap-2">
				<Input
					type="search"
					name="q"
					placeholder={$t("admin.users.search_placeholder")}
					bind:value={search}
					class="w-64"
				/>
				<Button type="submit" variant="secondary">{$t("admin.users.search")}</Button>
			</form>

			<Select.Root
				type="single"
				value={filters.status}
				onValueChange={(value) => apply({ status: value })}
			>
				<Select.Trigger class="w-40">
					{$t(`admin.users.status_${filters.status}`)}
				</Select.Trigger>
				<Select.Content>
					{#each statuses as status (status)}
						<Select.Item value={status}>{$t(`admin.users.status_${status}`)}</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>

			<div class="flex-1"></div>

			<Button href={exportHref()} variant="outline" download>
				<DownloadIcon />
				{$t("admin.users.export")}
			</Button>
		</div>
	</Card.Header>
	<Card.Content>
		{#if users.length === 0}
			<p class="text-sm text-muted-foreground">{$t("admin.users.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>{$t("admin.users.column_user")}</Table.Head>
						<Table.Head>{$t("admin.users.column_teams")}</Table.Head>
						<Table.Head>{$t("admin.users.column_status")}</Table.Head>
						<Table.Head>{$t("admin.users.column_last_login")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each users as user (user.id)}
						<Table.Row>
							<Table.Cell>
								<div class="flex items-center gap-3">
									<Avatar.Root class="size-8">
										<Avatar.Fallback>
											<UserIcon class="size-4" />
										</Avatar.Fallback>
									</Avatar.Root>
									<div>
										<a class="font-medium hover:underline" href={`/admin/users/${user.id}`}>
											{user.name || user.email}
										</a>
										<div class="text-xs text-muted-foreground">{user.email}</div>
									</div>
								</div>
							</Table.Cell>
							<Table.Cell>{user.teams}</Table.Cell>
							<Table.Cell>
								{#if user.status === "suspended"}
									<Badge variant="destructive">{$t("admin.users.status_suspended")}</Badge>
								{:else}
									<Badge variant="secondary">{$t("admin.users.status_active")}</Badge>
								{/if}
							</Table.Cell>
							<Table.Cell class="text-muted-foreground">
								{user.lastLogin || $t("admin.users.never")}
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Card.Content>
	<Card.Footer class="flex items-center justify-between">
		<p class="text-sm text-muted-foreground">
			{$t("admin.users.total", { values: { total: pagination.total } })}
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
	</Card.Footer>
</Card.Root>
