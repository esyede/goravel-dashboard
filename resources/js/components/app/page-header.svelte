<script>
	import PageTitle from "@/components/app/page-title.svelte";
	import { pageMeta } from "@/lib/page-meta.svelte.js";

	// Page title row inside the content panel. breadcrumbs ([{ label, href? }],
	// translated) are lifted into the shell header instead of being drawn here.
	let { title, description = "", breadcrumbs = [], actions = undefined } = $props();

	$effect(() => {
		pageMeta.crumbs = breadcrumbs;
		return () => {
			pageMeta.crumbs = [];
		};
	});
</script>

<PageTitle {title} />

<div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
	<div class="min-w-0">
		<h1 class="truncate text-lg font-semibold tracking-tight">{title}</h1>
		{#if description}
			<p class="text-sm text-muted-foreground">{description}</p>
		{/if}
	</div>
	{#if actions}
		<div class="flex shrink-0 flex-wrap items-center gap-2">
			{@render actions()}
		</div>
	{/if}
</div>
