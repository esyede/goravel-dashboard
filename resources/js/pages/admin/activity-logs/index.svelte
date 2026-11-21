<script>
	import Frame from "@/components/app/frame.svelte";
	import { activityLabel } from "@/lib/activity";
	import PageHeader from "@/components/app/page-header.svelte";
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import * as Table from "@/components/ui/table";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";

	let { entries, pagination, filters, actions = [] } = $props();

	// svelte-ignore state_referenced_locally
	let from = $state(filters.from);
	// svelte-ignore state_referenced_locally
	let to = $state(filters.to);

	const actorTypes = ["all", "user", "admin", "system"];

	function apply(next = {}) {
		const params = { action: filters.action, actorType: filters.actorType, from, to, page: 1, ...next };
		if (params.action === "all") {
			params.action = "";
		}
		for (const key of ["action", "from", "to"]) {
			if (!params[key]) {
				delete params[key];
			}
		}
		if (params.actorType === "all") {
			delete params.actorType;
		}
		if (params.page === 1) {
			delete params.page;
		}
		router.get("/admin/activity-logs", params, { preserveState: true, preserveScroll: true });
	}

	function onsubmit(event) {
		event.preventDefault();
		apply();
	}

	function pretty(json) {
		if (!json) {
			return "{}";
		}
		try {
			return JSON.stringify(JSON.parse(json), null, 2);
		} catch {
			return json;
		}
	}
</script>

<PageHeader title={$t("admin.activity.title")} description={$t("admin.activity.subtitle")} />

<Frame title={$t("admin.activity.list_title")} description={$t("admin.activity.total", { values: { total: pagination.total } })} flush>
	{#snippet toolbar()}
		<form {onsubmit} class="flex flex-wrap items-center gap-1.5">
			<Select.Root type="single" value={filters.action || "all"} onValueChange={(value) => apply({ action: value })}>
				<Select.Trigger size="sm" class="w-48 text-xs" aria-label={$t("admin.activity.filter_action")}>
					<span class="truncate">{filters.action ? activityLabel($t, filters.action) : $t("admin.activity.action_all")}</span>
				</Select.Trigger>
				<Select.Content>
					<Select.Item value="all">{$t("admin.activity.action_all")}</Select.Item>
					{#each actions as item (item)}
						<Select.Item value={item}>
							<span class="flex flex-col">
								<span>{activityLabel($t, item)}</span>
								<code class="text-[11px] text-muted-foreground">{item}</code>
							</span>
						</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
			<Select.Root type="single" value={filters.actorType} onValueChange={(value) => apply({ actorType: value })}>
				<Select.Trigger size="sm" class="w-32 text-xs" aria-label={$t("admin.activity.filter_actor")}>
					{$t(`admin.activity.actor_${filters.actorType}`)}
				</Select.Trigger>
				<Select.Content>
					{#each actorTypes as type (type)}
						<Select.Item value={type}>{$t(`admin.activity.actor_${type}`)}</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
			<Input type="date" bind:value={from} class="h-8 w-36 text-xs" aria-label={$t("admin.activity.filter_from")} />
			<span class="text-xs text-muted-foreground">–</span>
			<Input type="date" bind:value={to} class="h-8 w-36 text-xs" aria-label={$t("admin.activity.filter_to")} />
			<Button type="submit" variant="outline" size="sm">{$t("admin.activity.filter_apply")}</Button>
			<Button
				type="button"
				variant="ghost"
				size="sm"
				onclick={() => {
					from = "";
					to = "";
					router.get("/admin/activity-logs", {}, { preserveState: true, preserveScroll: true });
				}}
			>
				{$t("admin.activity.filter_reset")}
			</Button>
		</form>
	{/snippet}
	<div>
		{#if entries.length === 0}
			<p class="px-4 py-10 text-sm text-muted-foreground">{$t("admin.activity.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
						<Table.Head>{$t("admin.activity.column_time")}</Table.Head>
						<Table.Head>{$t("admin.activity.column_actor")}</Table.Head>
						<Table.Head>{$t("admin.activity.column_action")}</Table.Head>
						<Table.Head>{$t("admin.activity.column_subject")}</Table.Head>
						<Table.Head>{$t("admin.activity.column_team")}</Table.Head>
						<Table.Head class="text-right">{$t("admin.activity.column_details")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each entries as entry (entry.id)}
						<Table.Row>
							<Table.Cell class="whitespace-nowrap text-muted-foreground">{entry.createdAt}</Table.Cell>
							<Table.Cell>
								<p class="font-medium">{entry.actorName || "—"}</p>
								<p class="text-xs text-muted-foreground">{$t(`admin.activity.actor_${entry.actorType}`)}</p>
							</Table.Cell>
							<Table.Cell>
								<p class="first-letter:uppercase">{activityLabel($t, entry.action)}</p>
								<code class="text-[11px] text-muted-foreground">{entry.action}</code>
							</Table.Cell>
							<Table.Cell class="text-muted-foreground">
								{#if entry.subjectType}
									{entry.subjectType} #{entry.subjectId}
								{:else}
									—
								{/if}
							</Table.Cell>
							<Table.Cell class="text-muted-foreground">{entry.teamName || "—"}</Table.Cell>
							<Table.Cell class="text-right">
								<Dialog.Root>
									<Dialog.Trigger>
										{#snippet child({ props })}
											<Button variant="outline" size="sm" {...props}>
												{$t("admin.activity.details_open")}
											</Button>
										{/snippet}
									</Dialog.Trigger>
									<Dialog.Content class="max-w-2xl">
										<Dialog.Header>
											<Dialog.Title><code>{entry.action}</code></Dialog.Title>
											<Dialog.Description>{entry.createdAt}</Dialog.Description>
										</Dialog.Header>
										<div class="grid gap-2 text-sm">
											<div class="grid grid-cols-3 gap-2">
												<span class="text-muted-foreground">{$t("admin.activity.column_actor")}</span>
												<span class="col-span-2">
													{$t(`admin.activity.actor_${entry.actorType}`)}
													{entry.actorName ? `(${entry.actorName})` : ""}
												</span>
												<span class="text-muted-foreground">{$t("admin.activity.column_subject")}</span>
												<span class="col-span-2">
													{entry.subjectType ? `${entry.subjectType} #${entry.subjectId}` : "—"}
												</span>
												<span class="text-muted-foreground">{$t("admin.activity.column_team")}</span>
												<span class="col-span-2">{entry.teamName || "—"}</span>
												<span class="text-muted-foreground">{$t("admin.activity.field_ip")}</span>
												<span class="col-span-2">{entry.ip || "—"}</span>
												<span class="text-muted-foreground">{$t("admin.activity.field_agent")}</span>
												<span class="col-span-2 break-all">{entry.userAgent || "—"}</span>
											</div>
											<div>
												<p class="mb-1 text-muted-foreground">{$t("admin.activity.field_properties")}</p>
												<pre class="max-h-64 overflow-auto rounded-md bg-muted p-3 text-xs">{pretty(entry.properties)}</pre>
											</div>
										</div>
									</Dialog.Content>
								</Dialog.Root>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</div>
	{#snippet footer()}
	<div class="flex w-full flex-wrap items-center justify-between gap-2">
		<p class="text-sm text-muted-foreground">
			{$t("admin.activity.total", { values: { total: pagination.total } })}
		</p>
		<div class="flex items-center gap-2">
			<Button
				variant="outline"
				size="sm"
				disabled={pagination.page <= 1}
				onclick={() => apply({ page: pagination.page - 1 })}
			>
				{$t("admin.activity.prev")}
			</Button>
			<span class="text-sm text-muted-foreground">
				{$t("admin.activity.page_of", { values: { page: pagination.page, last: pagination.lastPage } })}
			</span>
			<Button
				variant="outline"
				size="sm"
				disabled={pagination.page >= pagination.lastPage}
				onclick={() => apply({ page: pagination.page + 1 })}
			>
				{$t("admin.activity.next")}
			</Button>
		</div>
	</div>
	{/snippet}
</Frame>
