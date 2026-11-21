<script>
	import { t, locale } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import Frame from "@/components/app/frame.svelte";
	import TrendBadge from "@/components/app/trend-badge.svelte";
	import MiniChart from "@/components/app/charts/mini-chart.svelte";
	import EllipsisIcon from "@lucide/svelte/icons/ellipsis";

	// KPI card in the reference's shape: icon · title · subtitle · menu, then a
	// raised panel with the figure, a delta pill, a caption and a 30-day mini
	// chart, then a two-up footer of supporting numbers.
	// badge: { tone, direction, text } · footer: [{ label, value }] · menu: [{ label, href }]
	let {
		icon,
		title,
		description = "",
		value,
		badge = null,
		caption = "",
		series = [],
		kind = "bars",
		color = "var(--color-chart-1)",
		footer = [],
		menu = [],
		children = undefined,
	} = $props();

	const fmt = $derived(new Intl.NumberFormat($locale ?? "en"));
	const shown = $derived(typeof value === "number" ? fmt.format(value) : value);
	const dayFmt = $derived(new Intl.DateTimeFormat($locale ?? "en", { day: "numeric", month: "short", timeZone: "UTC" }));
	const first = $derived(series[0] ? dayFmt.format(new Date(`${series[0].day}T00:00:00Z`)) : "");
</script>

{#snippet menuButton()}
	{#if menu.length}
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button variant="outline" size="icon-xs" aria-label={$t("app.more")} {...props}>
						<EllipsisIcon />
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end">
				{#each menu as item (item.href)}
					<DropdownMenu.Item onclick={() => router.visit(item.href)}>{item.label}</DropdownMenu.Item>
				{/each}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{/if}
{/snippet}

{#snippet footerRow()}
	<div class="grid w-full grid-cols-2 gap-3">
		{#each footer as item (item.label)}
			<div class="flex min-w-0 items-baseline gap-1.5">
				<span class="shrink-0 text-xs text-muted-foreground">{item.label}</span>
				<span class="truncate text-sm font-medium tabular-nums">{typeof item.value === "number" ? fmt.format(item.value) : item.value}</span>
			</div>
		{/each}
	</div>
{/snippet}

<Frame {icon} {title} {description} actions={menu.length ? menuButton : undefined} footer={footer.length ? footerRow : undefined}>
	<div class="flex flex-col gap-2">
		<div class="flex h-8 min-w-0 items-center gap-2.5">
			<span class="text-2xl font-semibold tracking-tight tabular-nums">{shown}</span>
			{#if badge}
				<TrendBadge tone={badge.tone} direction={badge.direction}>{badge.text}</TrendBadge>
			{/if}
		</div>
		{#if caption}
			<p class="truncate text-xs text-muted-foreground">{caption}</p>
		{/if}
		{#if children}
			{@render children()}
		{/if}
		{#if series.length}
			<MiniChart data={series} {kind} {color} />
			<div class="flex justify-between text-xs text-muted-foreground">
				<span>{first}</span>
				<span>{$t("app.chart.this_week")}</span>
				<span>{$t("app.chart.today")}</span>
			</div>
		{/if}
	</div>
</Frame>
