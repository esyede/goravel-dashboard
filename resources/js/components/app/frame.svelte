<script>
	import { cn } from "@/lib/utils.js";
	import IconTile from "@/components/app/icon-tile.svelte";

	// ReUI-style frame: an outer shell (same white as the panel) holding an optional header row
	// (icon tile · title · description · actions), one raised inner panel and an
	// optional footer row. The inner panel overlaps the shell border so the two
	// read as one object.
	let {
		title = "",
		heading = undefined,
		description = "",
		icon = undefined,
		actions = undefined,
		toolbar = undefined,
		footer = undefined,
		flush = false,
		tone = "default",
		class: className = "",
		panelClass = "",
		children,
	} = $props();
</script>

<section
	class={cn(
		"relative flex min-w-0 flex-col rounded-lg border bg-card bg-clip-padding",
		tone === "danger" && "border-destructive/30",
		className,
	)}
>
	{#if title || heading || actions || icon || toolbar}
		<header class="flex min-h-12 flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 py-2">
			<div class="flex min-w-0 items-center gap-2.5">
				{#if icon}
					<IconTile {icon} />
				{/if}
				<div class="flex min-w-0 flex-col gap-0.5">
					{#if heading}
						<h2 class="flex items-center gap-2 text-sm font-semibold {tone === 'danger' ? 'text-destructive' : ''}">{@render heading()}</h2>
					{:else if title}
						<h2 class="truncate text-sm font-semibold {tone === 'danger' ? 'text-destructive' : ''}">{title}</h2>
					{/if}
					{#if description}
						<p class="text-xs text-muted-foreground {icon ? 'truncate' : ''}">{description}</p>
					{/if}
				</div>
			</div>
			{#if toolbar}
				<div class="flex flex-wrap items-center gap-1.5">{@render toolbar()}</div>
			{/if}
			{#if actions}
				<div class="flex shrink-0 items-center gap-1.5">{@render actions()}</div>
			{/if}
		</header>
	{/if}
	<div
		class={cn(
			"relative -mx-px grow rounded-lg border bg-card bg-clip-padding",
			!footer && "-mb-px",
			!(title || heading || actions || icon || toolbar) && "-mt-px",
			flush
				? "overflow-hidden [&_td:first-child]:pl-4 [&_td:last-child]:pr-4 [&_th:first-child]:pl-4 [&_th:last-child]:pr-4"
				: "p-4",
			panelClass,
		)}
	>
		{@render children()}
	</div>
	{#if footer}
		<footer class="flex min-h-10 flex-wrap items-center gap-x-6 gap-y-2 px-4 py-2 text-sm">
			{@render footer()}
		</footer>
	{/if}
</section>
