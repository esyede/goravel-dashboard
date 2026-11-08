<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Badge } from "@/components/ui/badge";
	import { Input } from "@/components/ui/input";
	import * as Card from "@/components/ui/card";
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

<div>
	<h1 class="text-2xl font-semibold">{$t("admin.activity.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("admin.activity.subtitle")}</p>
</div>

<Card.Root class="mt-6">
	<Card.Header>
		<form {onsubmit} class="flex flex-wrap items-end gap-2">
			<div class="grid gap-1">
				<label class="text-xs text-muted-foreground" for="action">{$t("admin.activity.filter_action")}</label>
				<Select.Root
					type="single"
					value={filters.action || "all"}
					onValueChange={(value) => apply({ action: value })}
				>
					<Select.Trigger class="w-56" id="action">
						{filters.action || $t("admin.activity.action_all")}
					</Select.Trigger>
					<Select.Content>
						<Select.Item value="all">{$t("admin.activity.action_all")}</Select.Item>
						{#each actions as item (item)}
							<Select.Item value={item}>{item}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>

			<div class="grid gap-1">
				<label class="text-xs text-muted-foreground" for="actorType">{$t("admin.activity.filter_actor")}</label>
				<Select.Root
					type="single"
					value={filters.actorType}
					onValueChange={(value) => apply({ actorType: value })}
				>
					<Select.Trigger class="w-40" id="actorType">
						{$t(`admin.activity.actor_${filters.actorType}`)}
					</Select.Trigger>
					<Select.Content>
						{#each actorTypes as type (type)}
							<Select.Item value={type}>{$t(`admin.activity.actor_${type}`)}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>

			<div class="grid gap-1">
				<label class="text-xs text-muted-foreground" for="from">{$t("admin.activity.filter_from")}</label>
				<Input id="from" type="date" bind:value={from} class="w-40" />
			</div>
			<div class="grid gap-1">
				<label class="text-xs text-muted-foreground" for="to">{$t("admin.activity.filter_to")}</label>
				<Input id="to" type="date" bind:value={to} class="w-40" />
			</div>

			<Button type="submit" variant="secondary">{$t("admin.activity.filter_apply")}</Button>
			<Button
				type="button"
				variant="ghost"
				onclick={() => {
					from = "";
					to = "";
					router.get("/admin/activity-logs", {}, { preserveState: true, preserveScroll: true });
				}}
			>
				{$t("admin.activity.filter_reset")}
			</Button>
		</form>
	</Card.Header>
	<Card.Content>
		{#if entries.length === 0}
			<p class="text-sm text-muted-foreground">{$t("admin.activity.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row>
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
								<Badge variant={entry.actorType === "admin" ? "secondary" : entry.actorType === "system" ? "outline" : "default"}>
									{$t(`admin.activity.actor_${entry.actorType}`)}
								</Badge>
								{#if entry.actorName}
									<span class="ml-1 text-xs text-muted-foreground">{entry.actorName}</span>
								{/if}
							</Table.Cell>
							<Table.Cell><code class="text-xs">{entry.action}</code></Table.Cell>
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
	</Card.Content>
	<Card.Footer class="flex items-center justify-between">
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
	</Card.Footer>
</Card.Root>
