<script>
	import Frame from "@/components/app/frame.svelte";
	import PageHeader from "@/components/app/page-header.svelte";
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Badge } from "@/components/ui/badge";
	import { Input } from "@/components/ui/input";
	import * as Table from "@/components/ui/table";
	import * as Avatar from "@/components/ui/avatar";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";
	import SearchIcon from "@lucide/svelte/icons/search";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import EyeIcon from "@lucide/svelte/icons/eye";

	let { users, pagination, filters } = $props();

	// svelte-ignore state_referenced_locally
	let search = $state(filters.q);
	let impersonating = $state(null);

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

	function impersonate() {
		const user = impersonating;
		impersonating = null;
		router.post(`/admin/users/${user.id}/impersonate`);
	}

	function initials(name) {
		return (name || "?")
			.split(/[\s@.]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((part) => part[0].toUpperCase())
			.join("");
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

<PageHeader title={$t("admin.users.title")} description={$t("admin.users.subtitle")}>
	{#snippet actions()}
		<Button href={exportHref()} variant="outline" download>
			<DownloadIcon />
			{$t("admin.users.export")}
		</Button>
	{/snippet}
</PageHeader>

<Frame title={$t("admin.users.list_title")} description={$t("admin.users.total", { values: { total: pagination.total } })} flush>
	{#snippet toolbar()}
		<form {onsubmit} class="relative">
			<SearchIcon class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
			<Input
				type="search"
				name="q"
				placeholder={$t("admin.users.search_placeholder")}
				aria-label={$t("admin.users.search")}
				bind:value={search}
				class="h-8 w-56 pl-8 text-xs"
			/>
		</form>
		<Select.Root type="single" value={filters.status} onValueChange={(value) => apply({ status: value })}>
			<Select.Trigger size="sm" class="w-36 text-xs" aria-label={$t("admin.users.column_status")}>
				{$t(`admin.users.status_${filters.status}`)}
			</Select.Trigger>
			<Select.Content>
				{#each statuses as status (status)}
					<Select.Item value={status}>{$t(`admin.users.status_${status}`)}</Select.Item>
				{/each}
			</Select.Content>
		</Select.Root>
	{/snippet}
	<div>
		{#if users.length === 0}
			<p class="px-4 py-10 text-sm text-muted-foreground">{$t("admin.users.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
						<Table.Head>{$t("admin.users.column_user")}</Table.Head>
						<Table.Head>{$t("admin.users.column_teams")}</Table.Head>
						<Table.Head>{$t("admin.users.column_status")}</Table.Head>
						<Table.Head>{$t("admin.users.column_last_login")}</Table.Head>
						<Table.Head class="w-10"><span class="sr-only">{$t("admin.users.impersonate_action")}</span></Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each users as user (user.id)}
						<Table.Row>
							<Table.Cell>
								<div class="flex items-center gap-3">
									<Avatar.Root class="size-8">
										<Avatar.Fallback class="text-xs font-medium">
											{initials(user.name || user.email)}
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
							<Table.Cell>
								{#if user.teamList && user.teamList.length > 0}
									<a class="hover:underline" href={`/admin/teams/${user.teamList[0].id}`}>{user.teamList[0].name}</a>
								{:else}
									<span class="text-muted-foreground">—</span>
								{/if}
							</Table.Cell>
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
							<Table.Cell class="text-right">
								{#if user.status !== "suspended"}
									<Button
										variant="ghost"
										size="icon-sm"
										aria-label={$t("admin.users.impersonate_action")}
										onclick={() => (impersonating = user)}
									>
										<EyeIcon />
									</Button>
								{/if}
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>

			<Dialog.Root
				open={impersonating !== null}
				onOpenChange={(open) => {
					if (!open) impersonating = null;
				}}
			>
				<Dialog.Content>
					<Dialog.Header>
						<Dialog.Title>{$t("admin.users.impersonate_action")}</Dialog.Title>
						<Dialog.Description>{$t("admin.users.impersonate_confirm")}</Dialog.Description>
					</Dialog.Header>
					<Dialog.Footer>
						<Dialog.Close>
							{#snippet child({ props })}
								<Button variant="outline" {...props}>{$t("admin.users.cancel")}</Button>
							{/snippet}
						</Dialog.Close>
						<Button onclick={impersonate}>{$t("admin.users.impersonate_action")}</Button>
					</Dialog.Footer>
				</Dialog.Content>
			</Dialog.Root>
		{/if}
	</div>
	{#snippet footer()}
	<div class="flex w-full flex-wrap items-center justify-between gap-2">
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
	</div>
	{/snippet}
</Frame>
