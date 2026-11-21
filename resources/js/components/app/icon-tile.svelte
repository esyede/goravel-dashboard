<script>
	// Small elevated square that carries a section's icon (ReUI "icon-tile").
	let { icon } = $props();
	const Icon = $derived(icon);
</script>

<span
	class="inline-flex size-8 shrink-0 items-center justify-center rounded-md border-2 border-background bg-muted text-foreground shadow-[0_1px_3px_0_rgb(0_0_0/0.14)] dark:border dark:border-border"
	aria-hidden="true"
>
	<Icon class="size-4" />
</span>
