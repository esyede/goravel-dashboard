<script>
	import { t, locale } from "svelte-i18n";

	// Single-series daily chart (columns or area). One series → no legend box;
	// the card title names what is plotted. Marks use --color-chart-1 (validated
	// for both modes); all text uses text tokens.
	//
	// data: [{ day: "YYYY-MM-DD", count: number }]
	let { data = [], kind = "column", label = "", height = 200, color = "var(--color-chart-1)" } = $props();

	const PAD = { top: 20, right: 12, bottom: 26, left: 36 };

	let width = $state(640);
	let active = $state(null);

	const n = $derived(data.length);
	const innerW = $derived(Math.max(1, width - PAD.left - PAD.right));
	const innerH = $derived(height - PAD.top - PAD.bottom);
	const slot = $derived(innerW / Math.max(1, n));
	const max = $derived(Math.max(0, ...data.map((d) => d.count)));
	const total = $derived(data.reduce((sum, d) => sum + d.count, 0));

	// Clean ticks: 0 and steps of 1/2/5 × 10^k up to a rounded max.
	const ticks = $derived.by(() => {
		if (max === 0) {
			return [0, 1];
		}
		const raw = max / 3;
		const pow = 10 ** Math.floor(Math.log10(raw));
		const step = Math.max(1, [1, 2, 5, 10].map((m) => m * pow).find((s) => s >= raw));
		const top = Math.ceil(max / step) * step;
		const out = [];
		for (let v = 0; v <= top; v += step) {
			out.push(v);
		}
		return out;
	});
	const yMax = $derived(ticks[ticks.length - 1]);
	const baseline = $derived(PAD.top + innerH);

	const y = (v) => PAD.top + innerH - (v / yMax) * innerH;
	const cx = (i) => PAD.left + i * slot + slot / 2;

	const numberFmt = $derived(new Intl.NumberFormat($locale ?? "en"));
	const compactFmt = $derived(new Intl.NumberFormat($locale ?? "en", { notation: "compact" }));
	const dayFmt = $derived(new Intl.DateTimeFormat($locale ?? "en", { day: "numeric", month: "short", timeZone: "UTC" }));
	const longFmt = $derived(
		new Intl.DateTimeFormat($locale ?? "en", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" }),
	);
	const tickLabel = (v) => (yMax >= 10000 ? compactFmt.format(v) : numberFmt.format(v));
	const date = (day) => new Date(`${day}T00:00:00Z`);

	// Columns: ≤24px, 2px surface gap, 4px rounded data-end, square at the baseline.
	// Past days are a tint of the series hue; today (or the hovered day) is full
	// strength — emphasis on the current period, as in the reference dashboard.
	const barW = $derived(Math.max(1, Math.min(24, slot - 2)));
	function barPath(i, v) {
		const h = baseline - y(v);
		if (h <= 0) {
			return "";
		}
		const x = cx(i) - barW / 2;
		const r = Math.min(4, barW / 2, h);
		const top = baseline - h;
		return `M${x},${baseline}V${top + r}Q${x},${top} ${x + r},${top}H${x + barW - r}Q${x + barW},${top} ${x + barW},${top + r}V${baseline}Z`;
	}

	const linePath = $derived(data.map((d, i) => `${i ? "L" : "M"}${cx(i)},${y(d.count)}`).join(""));
	const areaPath = $derived(n ? `${linePath}L${cx(n - 1)},${baseline}L${cx(0)},${baseline}Z` : "");

	// Selective direct label: the latest value for an area chart (when it is not
	// zero — a "0" on the baseline is noise), otherwise the peak.
	const peakIndex = $derived(data.reduce((best, d, i) => (d.count > (data[best]?.count ?? -1) ? i : best), 0));
	const labelIndex = $derived(kind === "area" && n && data[n - 1].count > 0 ? n - 1 : peakIndex);

	// X labels: first, middle, last.
	const xLabels = $derived(n ? [...new Set([0, Math.floor((n - 1) / 2), n - 1])] : []);

	function pick(event) {
		const rect = event.currentTarget.getBoundingClientRect();
		const px = ((event.clientX - rect.left) / rect.width) * width;
		active = Math.min(n - 1, Math.max(0, Math.floor((px - PAD.left) / slot)));
	}

	function onkeydown(event) {
		if (!n) {
			return;
		}
		if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
			event.preventDefault();
			const step = event.key === "ArrowLeft" ? -1 : 1;
			active = Math.min(n - 1, Math.max(0, (active ?? n - 1) + (active === null ? 0 : step)));
		} else if (event.key === "Escape") {
			active = null;
		}
	}

	const tipLeft = $derived(active === null ? 0 : Math.min(92, Math.max(8, (cx(active) / width) * 100)));
</script>

<div class="relative" bind:clientWidth={width}>
	<!-- Focusable so keyboard users can step through days with the arrow keys. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		role="group"
		tabindex="0"
		aria-label={`${label}. ${$t("app.chart.keyboard_hint")}`}
		class="rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring"
		{onkeydown}
		onfocus={() => (active = active ?? n - 1)}
		onblur={() => (active = null)}
	>
		<svg viewBox={`0 0 ${width} ${height}`} width="100%" {height} class="block overflow-visible" aria-hidden="true">
			<!-- Recessive hairline grid + y ticks -->
			{#each ticks as tick (tick)}
				<line x1={PAD.left} x2={width - PAD.right} y1={y(tick)} y2={y(tick)} class="stroke-border" stroke-width="1" />
				<text x={PAD.left - 8} y={y(tick)} dy="0.32em" text-anchor="end" class="fill-muted-foreground text-[11px] tabular-nums">
					{tickLabel(tick)}
				</text>
			{/each}

			{#each xLabels as i (i)}
				<text
					x={cx(i)}
					y={height - 6}
					text-anchor={i === 0 ? "start" : i === n - 1 ? "end" : "middle"}
					class="fill-muted-foreground text-[11px]"
				>
					{dayFmt.format(date(data[i].day))}
				</text>
			{/each}

			{#if kind === "area"}
				<path d={areaPath} fill={color} fill-opacity="0.12" />
				<path d={linePath} fill="none" stroke={color} stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
				{#if active !== null}
					<line x1={cx(active)} x2={cx(active)} y1={PAD.top} y2={baseline} class="stroke-muted-foreground" stroke-width="1" />
				{/if}
				{#if n}
					{@const dot = active ?? n - 1}
					<circle cx={cx(dot)} cy={y(data[dot].count)} r="4" fill={color} stroke="var(--color-card)" stroke-width="2" />
				{/if}
			{:else}
				{#each data as d, i (d.day)}
					<path
						d={barPath(i, d.count)}
						fill={color}
						opacity={active === null ? (i === n - 1 ? 1 : 0.4) : active === i ? 1 : 0.25}
						class="transition-opacity"
					/>
				{/each}
			{/if}

			<!-- One sparing direct label -->
			{#if n && max > 0 && active === null}
				{@const v = data[labelIndex].count}
				<text
					x={cx(labelIndex)}
					y={y(v) - 8}
					text-anchor={labelIndex === n - 1 ? "end" : "middle"}
					class="fill-foreground text-[11px] font-medium tabular-nums"
				>
					{numberFmt.format(v)}
				</text>
			{/if}

			<!-- Hit layer: the whole plot, snapped to the nearest day -->
			<rect
				x={PAD.left}
				y={PAD.top}
				width={innerW}
				height={innerH}
				fill="transparent"
				onpointermove={pick}
				onpointerleave={() => (active = null)}
				role="presentation"
			/>
		</svg>

		{#if max === 0}
			<p class="pointer-events-none absolute inset-x-0 top-1/2 -translate-y-1/2 text-center text-sm text-muted-foreground">
				{$t("app.chart.empty")}
			</p>
		{/if}

		{#if active !== null && data[active]}
			<div
				class="pointer-events-none absolute top-0 z-10 -translate-x-1/2 rounded-md border bg-popover px-2.5 py-1.5 text-xs shadow-md"
				style="left: {tipLeft}%"
				role="status"
			>
				<p class="flex items-center gap-1.5">
					<span class="inline-block h-0.5 w-3 rounded-full" style="background: {color}"></span>
					<span class="font-semibold text-popover-foreground tabular-nums">{numberFmt.format(data[active].count)}</span>
				</p>
				<p class="text-muted-foreground">{longFmt.format(date(data[active].day))}</p>
			</div>
		{/if}
	</div>

	<details class="mt-2 text-xs text-muted-foreground">
		<summary class="cursor-pointer select-none hover:text-foreground">
			{$t("app.chart.show_table")} · {$t("app.chart.total", { values: { total: numberFmt.format(total) } })}
		</summary>
		<div class="mt-2 max-h-48 overflow-y-auto rounded-md border">
			<table class="w-full text-left">
				<caption class="sr-only">{label}</caption>
				<thead class="sticky top-0 bg-muted">
					<tr>
						<th scope="col" class="px-3 py-1.5 font-medium">{$t("app.chart.date")}</th>
						<th scope="col" class="px-3 py-1.5 text-right font-medium">{$t("app.chart.value")}</th>
					</tr>
				</thead>
				<tbody>
					{#each data as d (d.day)}
						<tr class="border-t">
							<td class="px-3 py-1">{longFmt.format(date(d.day))}</td>
							<td class="px-3 py-1 text-right text-foreground tabular-nums">{numberFmt.format(d.count)}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</details>
</div>
