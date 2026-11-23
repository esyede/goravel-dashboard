<script>
	import { t } from "svelte-i18n";
	import { cn } from "@/lib/utils.js";
	import ArrowLeftIcon from "@lucide/svelte/icons/arrow-left";
	import ArrowRightIcon from "@lucide/svelte/icons/arrow-right";

	// Numbered pager: first page, a window around the current page and the
	// last page, gaps collapsed into "…". onpage(n) is called with the target.
	// Always rendered so single-page lists show "← 1 →" like multi-page ones.
	let { page = 1, lastPage = 1, onpage } = $props();

	const items = $derived.by(() => {
		if (lastPage <= 9) {
			return Array.from({ length: lastPage }, (_, i) => i + 1);
		}
		// First, last and a window around the current page; near either end
		// the window widens so the bar keeps a steady width.
		const from = page <= 4 ? 2 : page >= lastPage - 3 ? lastPage - 5 : page - 1;
		const to = page <= 4 ? 6 : page >= lastPage - 3 ? lastPage - 1 : page + 1;
		const out = [1];
		if (from > 2) {
			out.push("gap-start");
		}
		for (let n = from; n <= to; n++) {
			out.push(n);
		}
		if (to < lastPage - 1) {
			out.push("gap-end");
		}
		out.push(lastPage);
		return out;
	});

	const base = "relative flex h-8 min-w-8 items-center justify-center px-2 text-sm tabular-nums transition-colors";
</script>

<nav class="flex flex-wrap items-center justify-center gap-0.5" aria-label={$t("app.pagination.label")}>
	<button
		type="button"
		class={cn(base, "rounded-md text-muted-foreground hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40")}
		disabled={page <= 1}
		onclick={() => onpage(page - 1)}
		aria-label={$t("app.pagination.previous")}
	>
		<ArrowLeftIcon class="size-4" />
	</button>
	{#each items as item (item)}
		{#if typeof item === "string"}
			<span class={cn(base, "text-muted-foreground")} aria-hidden="true">…</span>
		{:else}
			<button
				type="button"
				class={cn(
					base,
					"rounded-md",
					item === page
						? "font-medium text-foreground after:absolute after:inset-x-1.5 after:-top-px after:h-0.5 after:rounded-full after:bg-foreground"
						: "text-muted-foreground hover:bg-muted hover:text-foreground",
				)}
				aria-current={item === page ? "page" : undefined}
				onclick={() => item !== page && onpage(item)}
			>
				{item}
			</button>
		{/if}
	{/each}
	<button
		type="button"
		class={cn(base, "rounded-md text-muted-foreground hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40")}
		disabled={page >= lastPage}
		onclick={() => onpage(page + 1)}
		aria-label={$t("app.pagination.next")}
	>
		<ArrowRightIcon class="size-4" />
	</button>
</nav>
