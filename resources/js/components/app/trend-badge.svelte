<script>
	import TrendingUpIcon from "@lucide/svelte/icons/trending-up";
	import TrendingDownIcon from "@lucide/svelte/icons/trending-down";

	// Signed delta pill. tone: success | warning | danger | neutral. The arrow
	// carries direction so meaning never depends on colour alone.
	let { tone = "neutral", direction = "up", children } = $props();

	const tones = {
		success: "border-success/25 bg-success/10 text-success-foreground",
		warning: "border-warning/35 bg-warning/15 text-warning-foreground",
		danger: "border-destructive/25 bg-destructive/10 text-destructive",
		neutral: "border-border bg-muted text-muted-foreground",
	};
</script>

<span class="inline-flex h-5 shrink-0 items-center gap-1 rounded-sm border px-1.5 text-xs font-medium whitespace-nowrap tabular-nums {tones[tone]}">
	{#if direction === "up"}
		<TrendingUpIcon class="size-3" />
	{:else if direction === "down"}
		<TrendingDownIcon class="size-3" />
	{/if}
	{@render children()}
</span>
