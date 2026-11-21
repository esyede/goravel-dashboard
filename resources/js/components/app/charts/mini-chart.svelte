<script>
	import { locale } from "svelte-i18n";

	// Compact trend for a KPI card (h-16). Bars: past days dimmed, the latest
	// day at full strength. Area: thin line over a soft wash with the latest
	// point marked. Every mark has a native tooltip; the full numbers live in
	// the page's large chart / table.
	// data: [{ day, count }]
	let { data = [], kind = "bars", color = "var(--color-chart-1)", height = 64 } = $props();

	let width = $state(240);
	const n = $derived(data.length);
	const max = $derived(Math.max(1, ...data.map((d) => d.count)));
	const slot = $derived(width / Math.max(1, n));
	const y = (v) => height - 2 - (v / max) * (height - 8);
	const fmt = $derived(new Intl.DateTimeFormat($locale ?? "en", { day: "numeric", month: "short", timeZone: "UTC" }));
	const label = (d) => `${fmt.format(new Date(`${d.day}T00:00:00Z`))}: ${d.count}`;

	const linePath = $derived(data.map((d, i) => `${i ? "L" : "M"}${i * slot + slot / 2},${y(d.count)}`).join(""));
	const areaPath = $derived(n ? `${linePath}L${(n - 1) * slot + slot / 2},${height}L${slot / 2},${height}Z` : "");
	const gradientId = `mini-${Math.random().toString(36).slice(2, 8)}`;
</script>

<div class="h-16 w-full" bind:clientWidth={width}>
	<svg viewBox={`0 0 ${width} ${height}`} width="100%" {height} class="block overflow-visible" role="img" aria-hidden="true">
		{#if kind === "area"}
			<defs>
				<linearGradient id={gradientId} x1="0" x2="0" y1="0" y2="1">
					<stop offset="0%" stop-color={color} stop-opacity="0.35" />
					<stop offset="100%" stop-color={color} stop-opacity="0" />
				</linearGradient>
			</defs>
			<path d={areaPath} fill={`url(#${gradientId})`} />
			<path d={linePath} fill="none" stroke={color} stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
			{#if n}
				<circle cx={(n - 1) * slot + slot / 2} cy={y(data[n - 1].count)} r="3.5" fill={color} stroke="var(--color-card)" stroke-width="2" />
			{/if}
			{#each data as d, i (d.day)}
				<rect x={i * slot} y="0" width={slot} {height} fill="transparent"><title>{label(d)}</title></rect>
			{/each}
		{:else}
			{#each data as d, i (d.day)}
				{@const w = Math.max(2, Math.min(12, slot - 3))}
				{@const h = d.count > 0 ? Math.max(3, height - 2 - y(d.count)) : 2}
				<rect
					x={i * slot + (slot - w) / 2}
					y={height - h}
					width={w}
					height={h}
					rx="2"
					fill={d.count > 0 ? color : "var(--color-muted)"}
					opacity={i === n - 1 ? 1 : d.count > 0 ? 0.45 : 1}
				><title>{label(d)}</title></rect>
			{/each}
		{/if}
	</svg>
</div>
