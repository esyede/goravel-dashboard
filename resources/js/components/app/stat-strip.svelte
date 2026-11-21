<script>
	import { locale } from "svelte-i18n";

	// Row of key figures inside a raised panel, cells split by hairlines (the
	// reference's "Oct Revenue | Top Plan | …" band).
	// items: [{ label, value, note?, noteTone?, href?, meter?: { value, max, tone? } }]
	let { items = [] } = $props();

	const fmt = $derived(new Intl.NumberFormat($locale ?? "en"));
	const show = (value) => (typeof value === "number" ? fmt.format(value) : value);
	const cols = $derived({ 3: "lg:grid-cols-3", 4: "lg:grid-cols-4", 5: "lg:grid-cols-5" }[items.length] ?? "lg:grid-cols-4");
</script>

<div class="grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border shadow-xs {cols}">
	{#each items as item, i (item.label)}
		<svelte:element
			this={item.href ? "a" : "div"}
			href={item.href}
			class="flex flex-col gap-1.5 bg-card px-4 py-3.5 {items.length % 2 === 1 && i === items.length - 1
				? 'col-span-2 lg:col-span-1'
				: ''} {item.href ? 'transition-colors hover:bg-muted/60' : ''}"
		>
			<span class="text-xs text-muted-foreground">{item.label}</span>
			<span class="text-2xl font-semibold tracking-tight tabular-nums">{show(item.value)}</span>
			{#if item.meter}
				<span class="block h-1.5 w-full overflow-hidden rounded-full bg-muted">
					<span
						class="block h-full rounded-full {item.meter.tone === 'danger'
							? 'bg-destructive'
							: item.meter.tone === 'warn'
								? 'bg-warning'
								: 'bg-success'}"
						style="width: {Math.min(100, (item.meter.value / Math.max(1, item.meter.max)) * 100)}%"
					></span>
				</span>
			{/if}
			{#if item.note}
				<span class="text-xs {item.noteTone === 'danger' ? 'text-destructive' : item.noteTone === 'warn' ? 'text-warning-foreground' : 'text-muted-foreground'}">
					{item.note}
				</span>
			{/if}
		</svelte:element>
	{/each}
</div>
