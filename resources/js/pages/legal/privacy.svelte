<script module>
	export const layout = { wide: true };
</script>

<script>
	let { content = "" } = $props();
</script>

<article class="legal-content px-6 py-8 sm:px-10">
	{@html content}
</article>
