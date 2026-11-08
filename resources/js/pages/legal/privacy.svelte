<script module>
	export const layout = { wide: true };
</script>

<script>
	let { content = "" } = $props();
</script>

<article class="p-6 text-foreground">
	{@html content}
</article>
