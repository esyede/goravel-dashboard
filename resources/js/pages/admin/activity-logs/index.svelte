<script>
	import { t, locale } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { toast } from "svelte-sonner";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import * as Select from "@/components/ui/select";
	import Pagination from "@/components/app/pagination.svelte";
	import PageTitle from "@/components/app/page-title.svelte";
	import { activityLabel } from "@/lib/activity";
	import { cn } from "@/lib/utils.js";
	import SearchIcon from "@lucide/svelte/icons/search";
	import RefreshCwIcon from "@lucide/svelte/icons/refresh-cw";
	import UserIcon from "@lucide/svelte/icons/user";
	import ShieldIcon from "@lucide/svelte/icons/shield";
	import CpuIcon from "@lucide/svelte/icons/cpu";
	import LayersIcon from "@lucide/svelte/icons/layers";
	import TagIcon from "@lucide/svelte/icons/tag";
	import LinkIcon from "@lucide/svelte/icons/link";
	import XIcon from "@lucide/svelte/icons/x";

	// Audit trail in the log-viewer layout: facet sidebar on the left, the
	// filtered entries (newest first, server-paged) on the right.
	let { entries = [], pagination, filters, actions = [], facets = { actors: {}, categories: [] } } = $props();

	// svelte-ignore state_referenced_locally
	let search = $state(filters.q ?? "");
	// svelte-ignore state_referenced_locally
	let from = $state(filters.from ?? "");
	// svelte-ignore state_referenced_locally
	let to = $state(filters.to ?? "");
	let expanded = $state([]);

	const fmt = $derived(new Intl.NumberFormat($locale ?? "en"));
	const actorTotal = $derived(Object.values(facets.actors ?? {}).reduce((sum, n) => sum + n, 0));
	const categoryTotal = $derived((facets.categories ?? []).reduce((sum, c) => sum + c.count, 0));

	function visit(next = {}) {
		const params = {
			q: filters.q,
			action: filters.action,
			actorType: filters.actorType,
			category: filters.category,
			from: filters.from,
			to: filters.to,
			per_page: pagination.perPage !== 50 ? pagination.perPage : undefined,
			page: pagination.page,
			...next,
		};
		for (const key of Object.keys(params)) {
			const value = params[key];
			if (value === undefined || value === "" || value === null || (key === "actorType" && value === "all") || (key === "page" && value === 1)) {
				delete params[key];
			}
		}
		expanded = [];
		router.get("/admin/activity-logs", params, {
			preserveState: true,
			onSuccess: () => document.getElementById("activity-entries")?.scrollTo({ top: 0 }),
		});
	}

	function onsearch(event) {
		event.preventDefault();
		visit({ q: search, page: undefined });
	}

	function toggle(id) {
		expanded = expanded.includes(id) ? expanded.filter((x) => x !== id) : [...expanded, id];
	}

	function pretty(raw) {
		if (!raw) {
			return "";
		}
		try {
			return JSON.stringify(JSON.parse(raw), null, 2);
		} catch {
			return raw;
		}
	}

	async function copyLink(entry) {
		await navigator.clipboard.writeText(`${window.location.origin}${window.location.pathname}${window.location.search}#entry-${entry.id}`);
		toast.success($t("admin.logs.link_copied"));
	}

	const actorTypes = [
		{ value: "user", icon: UserIcon, text: "text-chart-3" },
		{ value: "admin", icon: ShieldIcon, text: "text-warning-foreground" },
		{ value: "system", icon: CpuIcon, text: "text-muted-foreground" },
	];
	const actorStyle = (type) => actorTypes.find((a) => a.value === type) ?? actorTypes[2];
	const categoryLabel = (name) => $t(`admin.activity.categories.${name}`, { default: name });

	const facetButton = "flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm transition-colors";
</script>

<PageTitle title={$t("admin.activity.title")} />

<div class="grid min-h-0 flex-1 gap-4 lg:grid-cols-[17rem_minmax(0,1fr)]">
	<!-- Facets -->
	<aside class="flex min-h-0 flex-col overflow-hidden rounded-lg border bg-card max-lg:max-h-96">
		<header class="flex h-11 shrink-0 items-center justify-between gap-2 border-b px-3">
			<span class="text-xs font-medium text-muted-foreground">{$t("admin.activity.filters_title")}</span>
			{#if filters.actorType !== "all" || filters.category || filters.action || filters.q || filters.from || filters.to}
				<Button
					variant="ghost"
					size="xs"
					onclick={() => {
						search = "";
						from = "";
						to = "";
						router.get("/admin/activity-logs", {}, { preserveState: true });
					}}
				>
					<XIcon />
					{$t("admin.activity.filter_reset")}
				</Button>
			{/if}
		</header>
		<div class="min-h-0 flex-1 overflow-y-auto p-2">
			<p class="px-2 pt-1 pb-1.5 text-xs text-muted-foreground">{$t("admin.activity.filter_actor")}</p>
			<ul class="grid gap-0.5">
				<li>
					<button
						type="button"
						class={cn(facetButton, filters.actorType === "all" ? "bg-muted font-medium" : "hover:bg-muted/60")}
						onclick={() => visit({ actorType: "all", page: undefined })}
					>
						<LayersIcon class="size-4 text-muted-foreground" />
						<span class="flex-1">{$t("admin.activity.actor_all")}</span>
						<span class="text-xs text-muted-foreground tabular-nums">{fmt.format(actorTotal)}</span>
					</button>
				</li>
				{#each actorTypes as type (type.value)}
					{@const Icon = type.icon}
					<li>
						<button
							type="button"
							class={cn(facetButton, filters.actorType === type.value ? "bg-muted font-medium" : "hover:bg-muted/60")}
							onclick={() => visit({ actorType: type.value, page: undefined })}
						>
							<Icon class={cn("size-4", type.text)} />
							<span class="flex-1">{$t(`admin.activity.actor_${type.value}`)}</span>
							<span class="text-xs text-muted-foreground tabular-nums">{fmt.format(facets.actors?.[type.value] ?? 0)}</span>
						</button>
					</li>
				{/each}
			</ul>

			<p class="mt-3 px-2 pt-1 pb-1.5 text-xs text-muted-foreground">{$t("admin.activity.filter_category")}</p>
			<ul class="grid gap-0.5">
				<li>
					<button
						type="button"
						class={cn(facetButton, !filters.category && !filters.action ? "bg-muted font-medium" : "hover:bg-muted/60")}
						onclick={() => visit({ category: undefined, action: undefined, page: undefined })}
					>
						<TagIcon class="size-4 text-muted-foreground" />
						<span class="flex-1">{$t("admin.activity.category_all")}</span>
						<span class="text-xs text-muted-foreground tabular-nums">{fmt.format(categoryTotal)}</span>
					</button>
				</li>
				{#each facets.categories ?? [] as category (category.name)}
					<li>
						<button
							type="button"
							class={cn(facetButton, filters.category === category.name ? "bg-muted font-medium" : "hover:bg-muted/60")}
							onclick={() => visit({ category: category.name, action: undefined, page: undefined })}
						>
							<span class="size-4"></span>
							<span class="flex-1 truncate">{categoryLabel(category.name)}</span>
							<span class="text-xs text-muted-foreground tabular-nums">{fmt.format(category.count)}</span>
						</button>
					</li>
				{/each}
			</ul>

			<p class="mt-3 px-2 pt-1 pb-1.5 text-xs text-muted-foreground">{$t("admin.activity.filter_dates")}</p>
			<form
				class="grid gap-1.5 px-2 pb-2"
				onsubmit={(event) => {
					event.preventDefault();
					visit({ from, to, page: undefined });
				}}
			>
				<Input type="date" bind:value={from} class="h-8 text-xs" aria-label={$t("admin.activity.filter_from")} />
				<Input type="date" bind:value={to} class="h-8 text-xs" aria-label={$t("admin.activity.filter_to")} />
				<Button type="submit" variant="outline" size="sm">{$t("admin.activity.filter_apply")}</Button>
			</form>
		</div>
	</aside>

	<!-- Entries -->
	<section class="flex min-h-[28rem] min-w-0 flex-col overflow-hidden rounded-lg border bg-card">
		<header class="flex shrink-0 flex-wrap items-center gap-2 border-b p-2">
			<form onsubmit={onsearch} class="relative min-w-48 flex-1">
				<SearchIcon class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
				<Input
					type="search"
					bind:value={search}
					placeholder={$t("admin.activity.search_placeholder")}
					aria-label={$t("admin.activity.search_placeholder")}
					class="h-9 border-transparent bg-muted/60 pl-8 shadow-none focus-visible:bg-background"
				/>
			</form>
			<Select.Root type="single" value={filters.action || "all"} onValueChange={(value) => visit({ action: value === "all" ? undefined : value, page: undefined })}>
				<Select.Trigger size="sm" class="w-52 text-xs" aria-label={$t("admin.activity.filter_action")}>
					<span class="truncate">{filters.action ? activityLabel($t, filters.action) : $t("admin.activity.action_all")}</span>
				</Select.Trigger>
				<Select.Content>
					<Select.Item value="all">{$t("admin.activity.action_all")}</Select.Item>
					{#each actions as item (item)}
						<Select.Item value={item}>
							<span class="flex flex-col">
								<span class="first-letter:uppercase">{activityLabel($t, item)}</span>
								<code class="text-[11px] text-muted-foreground">{item}</code>
							</span>
						</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
			<Button variant="ghost" size="icon-sm" onclick={() => router.reload()} aria-label={$t("admin.logs.follow")}>
				<RefreshCwIcon />
			</Button>
		</header>

		<div id="activity-entries" class="min-h-0 flex-1 overflow-y-auto">
			{#if entries.length === 0}
				<p class="px-4 py-10 text-center text-sm text-muted-foreground">{$t("admin.activity.empty")}</p>
			{:else}
				<ul class="divide-y text-sm">
					{#each entries as entry (entry.id)}
						{@const style = actorStyle(entry.actorType)}
						{@const Icon = style.icon}
						{@const open = expanded.includes(entry.id)}
						<li id={`entry-${entry.id}`}>
							<div
								class="grid grid-cols-[1.25rem_minmax(0,1fr)_auto] items-start gap-3 px-4 py-2 hover:bg-muted/40 lg:grid-cols-[1.25rem_4.5rem_10.5rem_9rem_minmax(0,1fr)_auto]"
							>
								<Icon class={cn("mt-0.5 size-4", style.text)} />
								<button type="button" class={cn("hidden text-left font-medium lg:block", style.text)} onclick={() => toggle(entry.id)} aria-expanded={open}>
									{$t(`admin.activity.actor_${entry.actorType}`)}
								</button>
								<span class="hidden whitespace-nowrap text-muted-foreground tabular-nums lg:block">{entry.createdAt}</span>
								<span class="hidden truncate lg:block">
									{#if entry.actorType === "user" && entry.actorId}
										<a href={`/admin/users/${entry.actorId}`} class="hover:underline">{entry.actorName || "—"}</a>
									{:else}
										{entry.actorName || "—"}
									{/if}
								</span>
								<button type="button" class="min-w-0 text-left" onclick={() => toggle(entry.id)} aria-expanded={open}>
									<span class="block truncate first-letter:uppercase">
										<span class="lg:hidden">{entry.actorName || $t(`admin.activity.actor_${entry.actorType}`)} · </span>{activityLabel($t, entry.action)}
									</span>
									<span class="block truncate font-mono text-[11px] text-muted-foreground">
										{entry.action}{entry.teamName ? ` · ${entry.teamName}` : ""}
									</span>
								</button>
								<button
									type="button"
									class="flex items-center gap-1 text-xs text-muted-foreground tabular-nums hover:text-foreground"
									onclick={() => copyLink(entry)}
									title={$t("admin.logs.copy_link")}
								>
									{entry.id}
									<LinkIcon class="size-3" />
								</button>
							</div>
							{#if open}
								<div class="grid gap-3 border-t bg-muted/30 px-4 py-3 pl-[2.75rem] text-xs">
									<dl class="grid gap-x-6 gap-y-1.5 sm:grid-cols-[8rem_minmax(0,1fr)]">
										<dt class="text-muted-foreground lg:hidden">{$t("admin.activity.column_time")}</dt>
										<dd class="tabular-nums lg:hidden">{entry.createdAt}</dd>
										<dt class="text-muted-foreground">{$t("admin.activity.column_subject")}</dt>
										<dd>
											{#if entry.subjectType === "user" && entry.subjectId}
												<a href={`/admin/users/${entry.subjectId}`} class="hover:underline">{entry.subjectType} #{entry.subjectId}</a>
											{:else if entry.subjectType === "team" && entry.subjectId}
												<a href={`/admin/teams/${entry.subjectId}`} class="hover:underline">{entry.subjectType} #{entry.subjectId}</a>
											{:else}
												{entry.subjectType ? `${entry.subjectType} #${entry.subjectId}` : "—"}
											{/if}
										</dd>
										<dt class="text-muted-foreground">{$t("admin.activity.column_team")}</dt>
										<dd>{entry.teamName || "—"}</dd>
										<dt class="text-muted-foreground">{$t("admin.activity.field_ip")}</dt>
										<dd class="font-mono">{entry.ip || "—"}</dd>
										<dt class="text-muted-foreground">{$t("admin.activity.field_agent")}</dt>
										<dd class="break-all">{entry.userAgent || "—"}</dd>
									</dl>
									{#if entry.properties && entry.properties !== "null"}
										<div>
											<p class="mb-1 text-muted-foreground">{$t("admin.activity.field_properties")}</p>
											<pre class="max-h-64 overflow-auto rounded-md border bg-background p-3 font-mono leading-relaxed">{pretty(entry.properties)}</pre>
										</div>
									{/if}
								</div>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</div>

		<footer class="flex shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t px-4 py-2">
			<div class="flex items-center gap-3">
				<span class="text-xs whitespace-nowrap text-muted-foreground tabular-nums">
					{$t("admin.logs.entries_range", {
						values: {
							from: fmt.format(pagination.total ? (pagination.page - 1) * pagination.perPage + 1 : 0),
							to: fmt.format(Math.min(pagination.page * pagination.perPage, pagination.total)),
							total: fmt.format(pagination.total),
						},
					})}
				</span>
				<select
					class="h-7 rounded-md border bg-background px-2 text-xs"
					value={pagination.perPage}
					onchange={(event) => visit({ per_page: Number(event.currentTarget.value), page: undefined })}
					aria-label={$t("admin.logs.per_page")}
				>
					{#each [25, 50, 100] as size (size)}
						<option value={size}>{$t("admin.logs.per_page_option", { values: { count: size } })}</option>
					{/each}
				</select>
			</div>
			<Pagination page={pagination.page} lastPage={pagination.lastPage} onpage={(n) => visit({ page: n })} />
		</footer>
	</section>
</div>
