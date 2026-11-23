<script>
	import { t, locale } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import * as Dialog from "@/components/ui/dialog";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import { cn } from "@/lib/utils.js";
	import { pageMeta } from "@/lib/page-meta.svelte.js";
	import SearchIcon from "@lucide/svelte/icons/search";
	import ArrowRightIcon from "@lucide/svelte/icons/arrow-right";
	import RefreshCwIcon from "@lucide/svelte/icons/refresh-cw";
	import FolderIcon from "@lucide/svelte/icons/folder";
	import EllipsisVerticalIcon from "@lucide/svelte/icons/ellipsis-vertical";
	import ChevronDownIcon from "@lucide/svelte/icons/chevron-down";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import TrashIcon from "@lucide/svelte/icons/trash-2";
	import ListChecksIcon from "@lucide/svelte/icons/list-checks";
	import CheckIcon from "@lucide/svelte/icons/check";
	import FileTextIcon from "@lucide/svelte/icons/file-text";
	import CircleAlertIcon from "@lucide/svelte/icons/circle-alert";
	import TriangleAlertIcon from "@lucide/svelte/icons/triangle-alert";
	import InfoIcon from "@lucide/svelte/icons/info";
	import BugIcon from "@lucide/svelte/icons/bug";
	import LinkIcon from "@lucide/svelte/icons/link";
	import { toast } from "svelte-sonner";
	import Pagination from "@/components/app/pagination.svelte";
	import PageTitle from "@/components/app/page-title.svelte";

	// Two-pane log viewer: file list on the left, the selected file's parsed
	// entries (or "search all files" results) on the right.
	let { files = [], file = null, log = null, levels = [], query = "", searchPage = null, limit = 300 } = $props();

	// ---- file list -------------------------------------------------------
	let sort = $state("newest");
	let selecting = $state(false);
	let selected = $state([]);
	let confirm = $state(null);
	let processing = $state(false);

	const sorted = $derived(
		[...files].sort((a, b) =>
			sort === "name" ? a.name.localeCompare(b.name) : sort === "oldest" ? a.modified.localeCompare(b.modified) : b.modified.localeCompare(a.modified),
		),
	);
	const sorts = [
		{ value: "newest", label: "admin.logs.sort_newest" },
		{ value: "oldest", label: "admin.logs.sort_oldest" },
		{ value: "name", label: "admin.logs.sort_name" },
	];

	function formatSize(bytes) {
		if (bytes >= 1024 * 1024) {
			return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
		}
		if (bytes >= 1024) {
			return `${(bytes / 1024).toFixed(2)} KB`;
		}
		return `${bytes} B`;
	}

	function toggle(name) {
		selected = selected.includes(name) ? selected.filter((n) => n !== name) : [...selected, name];
	}

	function stopSelecting() {
		selecting = false;
		selected = [];
	}

	const track = {
		onStart: () => (processing = true),
		onFinish: () => {
			processing = false;
			confirm = null;
		},
	};

	function runConfirm() {
		if (confirm.kind === "one") {
			router.delete(`/admin/logs/${confirm.name}`, track);
		} else {
			router.delete("/admin/logs", { ...track, data: { files: selected }, onSuccess: stopSelecting });
		}
	}

	// ---- search ----------------------------------------------------------
	// svelte-ignore state_referenced_locally
	let search = $state(query);

	function searchHere(event) {
		event.preventDefault();
		const params = search ? { q: search } : {};
		router.get(file ? `/admin/logs/${file}` : "/admin/logs", params, { preserveScroll: true });
	}

	function searchAll() {
		router.get("/admin/logs", search ? { q: search } : {});
	}

	// ---- entries (paged server-side) -------------------------------------
	const entries = $derived(log?.entries ?? []);
	const counts = $derived(log?.counts ?? {});
	const allCount = $derived(Object.values(counts).reduce((sum, n) => sum + n, 0));
	let expanded = $state([]);

	function visit(next = {}) {
		const params = {
			q: query || undefined,
			levels: levels.length ? levels.join(",") : undefined,
			per_page: log?.perPage && log.perPage !== 25 ? log.perPage : undefined,
			page: log?.page > 1 ? log.page : undefined,
			...next,
		};
		for (const key of Object.keys(params)) {
			if (params[key] === undefined || params[key] === "" || (key === "page" && params[key] === 1)) {
				delete params[key];
			}
		}
		expanded = [];
		router.get(`/admin/logs/${file}`, params, {
			preserveState: true,
			onSuccess: () => document.getElementById("log-entries")?.scrollTo({ top: 0 }),
		});
	}

	function visitSearch(next = {}) {
		const params = {
			q: query || undefined,
			per_page: searchPage?.perPage !== 25 ? searchPage?.perPage : undefined,
			page: searchPage?.page > 1 ? searchPage.page : undefined,
			...next,
		};
		for (const key of Object.keys(params)) {
			if (params[key] === undefined || params[key] === "" || (key === "page" && params[key] === 1)) {
				delete params[key];
			}
		}
		router.get("/admin/logs", params, {
			preserveState: true,
			onSuccess: () => document.getElementById("log-entries")?.scrollTo({ top: 0 }),
		});
	}

	function toggleLevel(group) {
		const next = levels.includes(group) ? levels.filter((l) => l !== group) : [...levels, group];
		visit({ levels: next.length ? next.join(",") : undefined, page: undefined });
	}

	const levelTone = {
		error: "border-destructive/25 bg-destructive/10 text-destructive",
		warning: "border-warning/35 bg-warning/15 text-warning-foreground",
		info: "border-chart-3/25 bg-chart-3/10 text-chart-3",
		debug: "border-border bg-muted text-muted-foreground",
	};
	const levelText = {
		error: "text-destructive",
		warning: "text-warning-foreground",
		info: "text-chart-3",
		debug: "text-muted-foreground",
	};
	const levelIcon = { error: CircleAlertIcon, warning: TriangleAlertIcon, info: InfoIcon, debug: BugIcon };

	function toggleEntry(index) {
		expanded = expanded.includes(index) ? expanded.filter((x) => x !== index) : [...expanded, index];
	}

	async function copyLink(entry) {
		const url = `${window.location.origin}/admin/logs/${file}${window.location.search}#entry-${entry.index}`;
		await navigator.clipboard.writeText(url);
		toast.success($t("admin.logs.link_copied"));
	}

	function parts(text) {
		if (!query || !text.includes(query)) {
			return [{ text, hit: false }];
		}
		return text.split(query).flatMap((piece, i) => (i ? [{ text: query, hit: true }, { text: piece, hit: false }] : [{ text: piece, hit: false }]));
	}

	const results = $derived(searchPage?.matches ?? []);
	const grouped = $derived(
		results.reduce((acc, r) => {
			(acc[r.file] ??= []).push(r);
			return acc;
		}, {}),
	);

	const current = $derived(files.find((f) => f.name === file));
	const fmt = $derived(new Intl.NumberFormat($locale ?? "en"));

	$effect(() => {
		pageMeta.crumbs = file
			? [{ label: $t("admin.nav.system") }, { label: $t("admin.nav.logs"), href: "/admin/logs" }, { label: file }]
			: [];
		return () => {
			pageMeta.crumbs = [];
		};
	});
</script>

<PageTitle title={$t("admin.logs.title")} />

<div class="grid min-h-0 flex-1 gap-4 lg:grid-cols-[20rem_minmax(0,1fr)]">
	<!-- File list -->
	<aside class="flex max-h-80 min-h-0 flex-col overflow-hidden rounded-lg border bg-card lg:max-h-none">
		<header class="flex h-11 shrink-0 items-center justify-between gap-2 border-b px-3">
			<span class="text-xs font-medium text-muted-foreground">{$t("admin.logs.files_title")} · {files.length}</span>
			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button variant="ghost" size="xs" {...props}>
							{$t(sorts.find((s) => s.value === sort).label)}
							<ChevronDownIcon />
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end">
					{#each sorts as option (option.value)}
						<DropdownMenu.Item onclick={() => (sort = option.value)}>
							<span class="flex-1">{$t(option.label)}</span>
							{#if sort === option.value}
								<CheckIcon />
							{/if}
						</DropdownMenu.Item>
					{/each}
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		</header>

		<div class="min-h-0 flex-1 overflow-y-auto p-2">
			<p class="flex items-center gap-2 px-2 py-1.5 text-xs text-muted-foreground">
				<FolderIcon class="size-3.5" />
				storage/logs
			</p>
			{#if sorted.length === 0}
				<p class="px-2 py-6 text-sm text-muted-foreground">{$t("admin.logs.empty")}</p>
			{:else}
				<ul class="grid gap-1">
					{#each sorted as item (item.name)}
						{@const active = item.name === file}
						<li
							class={cn(
								"group flex items-center rounded-md border transition-colors",
								active ? "border-foreground/20 bg-muted" : "border-transparent hover:bg-muted/60",
							)}
						>
							{#if selecting}
								<label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 px-2.5 py-2">
									<input
										type="checkbox"
										class="size-4 shrink-0 accent-foreground"
										checked={selected.includes(item.name)}
										onchange={() => toggle(item.name)}
									/>
									<span class="min-w-0 flex-1 truncate text-sm">{item.name}</span>
									<span class="shrink-0 text-xs text-muted-foreground tabular-nums">{formatSize(item.size)}</span>
								</label>
							{:else}
								<a href={`/admin/logs/${item.name}`} class="flex min-w-0 flex-1 items-center gap-2 py-2 pl-2.5">
									<span class={cn("min-w-0 flex-1 truncate text-sm", active && "font-medium")}>{item.name}</span>
									<span class="shrink-0 text-xs text-muted-foreground tabular-nums">{formatSize(item.size)}</span>
								</a>
								<DropdownMenu.Root>
									<DropdownMenu.Trigger>
										{#snippet child({ props })}
											<Button variant="ghost" size="icon-xs" class="mx-1 text-muted-foreground" aria-label={$t("app.more")} {...props}>
												<EllipsisVerticalIcon />
											</Button>
										{/snippet}
									</DropdownMenu.Trigger>
									<DropdownMenu.Content align="start" class="w-48">
										<DropdownMenu.Item onclick={() => (window.location.href = `/admin/logs/${item.name}/download`)}>
											<DownloadIcon />
											{$t("admin.logs.download")}
										</DropdownMenu.Item>
										<DropdownMenu.Separator />
										<DropdownMenu.Item variant="destructive" onclick={() => (confirm = { kind: "one", name: item.name })}>
											<TrashIcon />
											{$t("admin.logs.delete")}
										</DropdownMenu.Item>
										<DropdownMenu.Item
											variant="destructive"
											onclick={() => {
												selecting = true;
												selected = [item.name];
											}}
										>
											<ListChecksIcon />
											{$t("admin.logs.delete_multiple")}
										</DropdownMenu.Item>
									</DropdownMenu.Content>
								</DropdownMenu.Root>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</div>

		{#if selecting}
			<footer class="flex shrink-0 items-center justify-between gap-2 border-t px-3 py-2">
				<span class="text-xs text-muted-foreground">{$t("admin.logs.selected", { values: { count: selected.length } })}</span>
				<div class="flex gap-1.5">
					<Button variant="ghost" size="xs" onclick={stopSelecting}>{$t("admin.logs.cancel")}</Button>
					<Button variant="destructive" size="xs" disabled={selected.length === 0} onclick={() => (confirm = { kind: "many" })}>
						{$t("admin.logs.delete_selected")}
					</Button>
				</div>
			</footer>
		{/if}
	</aside>

	<!-- Viewer -->
	<section class="flex min-h-[28rem] min-w-0 flex-col overflow-hidden rounded-lg border bg-card">
		<header class="flex shrink-0 items-center gap-2 border-b p-2">
			<form onsubmit={searchHere} class="relative min-w-0 flex-1">
				<SearchIcon class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
				<Input
					type="search"
					bind:value={search}
					placeholder={file ? $t("admin.logs.search_file_placeholder", { values: { file } }) : $t("admin.logs.search_all_placeholder")}
					aria-label={$t("admin.logs.search")}
					class="h-9 border-transparent bg-muted/60 pl-8 shadow-none focus-visible:bg-background"
				/>
			</form>
			<Button variant="outline" size="sm" onclick={searchAll}>
				{$t("admin.logs.search_all")}
				<ArrowRightIcon />
			</Button>
			<Button variant="ghost" size="icon-sm" onclick={() => router.reload()} aria-label={$t("admin.logs.follow")}>
				<RefreshCwIcon />
			</Button>
		</header>

		{#if file}
			<div class="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-2 border-b px-4 py-2.5">
				<div class="flex min-w-0 items-center gap-2">
					<FileTextIcon class="size-4 shrink-0 text-muted-foreground" />
					<span class="truncate text-sm font-medium">{file}</span>
					{#if current}
						<span class="shrink-0 text-xs text-muted-foreground tabular-nums">{formatSize(current.size)} · {current.modified}</span>
					{/if}
				</div>
				<div class="flex flex-wrap items-center gap-1">
					<button
						type="button"
						class={cn("h-6 rounded-sm border px-2 text-xs", levels.length === 0 ? "border-foreground/20 bg-muted font-medium" : "border-transparent text-muted-foreground hover:bg-muted")}
						onclick={() => visit({ levels: undefined, page: undefined })}
					>
						{$t("admin.logs.all_levels")}
						<span class="ml-1 tabular-nums">{fmt.format(allCount)}</span>
					</button>
					{#each ["error", "warning", "info", "debug"] as group (group)}
						{#if counts[group]}
							<button
								type="button"
								class={cn("h-6 rounded-sm border px-2 text-xs", levels.includes(group) ? levelTone[group] + " font-medium" : "border-transparent text-muted-foreground hover:bg-muted")}
								onclick={() => toggleLevel(group)}
							>
								{$t(`admin.logs.level_${group}`)}
								<span class="ml-1 tabular-nums">{fmt.format(counts[group])}</span>
							</button>
						{/if}
					{/each}
				</div>
				<Button
					variant="outline"
					size="icon-xs"
					class="ml-auto"
					href={`/admin/logs/${file}/download`}
					download
					aria-label={$t("admin.logs.download")}
					title={$t("admin.logs.download")}
				>
					<DownloadIcon />
				</Button>
			</div>

			<div id="log-entries" class="min-h-0 flex-1 overflow-y-auto">
				{#if entries.length === 0}
					<p class="px-4 py-10 text-center text-sm text-muted-foreground">
						{query ? $t("admin.logs.no_results", { values: { query } }) : $t("admin.logs.no_entries")}
					</p>
				{:else}
					<ul class="divide-y text-sm">
						{#each entries as entry (entry.index)}
							{@const open = expanded.includes(entry.index)}
							{@const Icon = levelIcon[entry.group]}
							<li id={`entry-${entry.index}`}>
								<div
									class="grid grid-cols-[1.25rem_5.5rem_minmax(0,1fr)_auto] items-start gap-3 px-4 py-2 hover:bg-muted/40 lg:grid-cols-[1.25rem_5rem_10.5rem_5.5rem_minmax(0,1fr)_auto]"
								>
									<Icon class={cn("mt-0.5 size-4", levelText[entry.group])} />
									<button
										type="button"
										class={cn("text-left font-medium capitalize", levelText[entry.group])}
										onclick={() => toggleEntry(entry.index)}
										aria-expanded={open}
									>
										{entry.level}
									</button>
									<span class="hidden whitespace-nowrap text-muted-foreground tabular-nums lg:block">{entry.time.slice(0, 19)}</span>
									<span class="hidden truncate text-muted-foreground lg:block">{entry.env}</span>
									<button
										type="button"
										class={cn("min-w-0 text-left", open ? "break-words whitespace-pre-wrap" : "truncate")}
										onclick={() => toggleEntry(entry.index)}
									>
										{#each parts(entry.message) as part, p (p)}{#if part.hit}<mark class="rounded-sm bg-warning/30 text-foreground">{part.text}</mark>{:else}{part.text}{/if}{/each}
									</button>
									<button
										type="button"
										class="flex items-center gap-1 text-xs text-muted-foreground tabular-nums hover:text-foreground"
										onclick={() => copyLink(entry)}
										title={$t("admin.logs.copy_link")}
									>
										{entry.index}
										<LinkIcon class="size-3" />
									</button>
								</div>
								{#if open}
									<div class="border-t bg-muted/30 px-4 py-3 pl-[2.75rem]">
										<p class="mb-2 text-xs text-muted-foreground lg:hidden">{entry.time} · {entry.env}</p>
										{#if entry.extra}
											<pre class="overflow-x-auto font-mono text-xs leading-relaxed text-muted-foreground">{entry.extra}</pre>
										{:else}
											<p class="text-xs text-muted-foreground">{$t("admin.logs.no_details")}</p>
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
							from: fmt.format(log.total ? (log.page - 1) * log.perPage + 1 : 0),
							to: fmt.format(Math.min(log.page * log.perPage, log.total)),
							total: fmt.format(log.total),
						},
					})}
				</span>
				<select
					class="h-7 rounded-md border bg-background px-2 text-xs"
					value={log.perPage}
					onchange={(event) => visit({ per_page: Number(event.currentTarget.value), page: undefined })}
					aria-label={$t("admin.logs.per_page")}
				>
					{#each [25, 50, 100] as size (size)}
						<option value={size}>{$t("admin.logs.per_page_option", { values: { count: size } })}</option>
					{/each}
				</select>
				</div>
				<Pagination page={log.page} lastPage={log.lastPage} onpage={(n) => visit({ page: n })} />
			</footer>
		{:else if query}
			<div id="log-entries" class="min-h-0 flex-1 overflow-y-auto">
				<p class="border-b px-4 py-2.5 text-xs text-muted-foreground">
					{$t("admin.logs.results_title", { values: { count: fmt.format(searchPage.total), query } })}
					{#if searchPage.capped}
						· {$t("admin.logs.results_capped", { values: { limit } })}
					{/if}
				</p>
				{#if results.length === 0}
					<p class="px-4 py-10 text-center text-sm text-muted-foreground">{$t("admin.logs.no_results", { values: { query } })}</p>
				{:else}
					{#each Object.entries(grouped) as [name, lines] (name)}
						<div class="border-b last:border-0">
							<a
								href={`/admin/logs/${name}?q=${encodeURIComponent(query)}`}
								class="flex items-center justify-between gap-2 bg-muted/40 px-4 py-2 text-sm font-medium hover:bg-muted"
							>
								<span class="flex items-center gap-2"><FileTextIcon class="size-4 text-muted-foreground" />{name}</span>
								<span class="text-xs font-normal text-muted-foreground">{lines.length}</span>
							</a>
							<ul class="font-mono text-xs">
								{#each lines as line (line.line)}
									<li class="grid grid-cols-[3.5rem_minmax(0,1fr)] gap-3 px-4 py-1.5">
										<span class="text-right text-muted-foreground tabular-nums">{line.line}</span>
										<span class="truncate">
											{#each parts(line.text) as part, p (p)}{#if part.hit}<mark class="rounded-sm bg-warning/30 text-foreground">{part.text}</mark>{:else}{part.text}{/if}{/each}
										</span>
									</li>
								{/each}
							</ul>
						</div>
					{/each}
				{/if}
			</div>
			<footer class="flex shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t px-4 py-2">
				<div class="flex items-center gap-3">
				<span class="text-xs whitespace-nowrap text-muted-foreground tabular-nums">
					{$t("admin.logs.entries_range", {
						values: {
							from: fmt.format(searchPage.total ? (searchPage.page - 1) * searchPage.perPage + 1 : 0),
							to: fmt.format(Math.min(searchPage.page * searchPage.perPage, searchPage.total)),
							total: fmt.format(searchPage.total),
						},
					})}
				</span>
				<select
					class="h-7 rounded-md border bg-background px-2 text-xs"
					value={searchPage.perPage}
					onchange={(event) => visitSearch({ per_page: Number(event.currentTarget.value), page: undefined })}
					aria-label={$t("admin.logs.per_page")}
				>
					{#each [25, 50, 100] as size (size)}
						<option value={size}>{$t("admin.logs.per_page_option", { values: { count: size } })}</option>
					{/each}
				</select>
				</div>
				<Pagination page={searchPage.page} lastPage={searchPage.lastPage} onpage={(n) => visitSearch({ page: n })} />
			</footer>
		{:else}
			<div class="flex flex-1 items-center justify-center p-10 text-sm text-muted-foreground">{$t("admin.logs.empty_select")}</div>
		{/if}
	</section>
</div>

<Dialog.Root open={confirm !== null} onOpenChange={(open) => !open && (confirm = null)}>
	<Dialog.Content>
		{#if confirm}
			<Dialog.Header>
				<Dialog.Title>{confirm.kind === "one" ? $t("admin.logs.delete_title") : $t("admin.logs.delete_many_title")}</Dialog.Title>
				<Dialog.Description>
					{confirm.kind === "one"
						? $t("admin.logs.delete_confirm", { values: { file: confirm.name } })
						: $t("admin.logs.delete_many_confirm", { values: { count: selected.length } })}
				</Dialog.Description>
			</Dialog.Header>
			<Dialog.Footer>
				<Button variant="outline" onclick={() => (confirm = null)}>{$t("admin.logs.cancel")}</Button>
				<Button variant="destructive" disabled={processing} onclick={runConfirm}>{$t("admin.logs.delete")}</Button>
			</Dialog.Footer>
		{/if}
	</Dialog.Content>
</Dialog.Root>
