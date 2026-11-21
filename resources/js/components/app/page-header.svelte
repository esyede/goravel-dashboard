<script>
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";

	// breadcrumbs: [{ label, href? }] — already translated labels.
	let { title, description = "", breadcrumbs = [], actions = undefined } = $props();
</script>

<div class="mb-6">
	{#if breadcrumbs.length > 0}
		<nav class="mb-2 flex flex-wrap items-center gap-1 text-sm text-muted-foreground" aria-label="Breadcrumb">
			{#each breadcrumbs as crumb, index (index)}
				{#if index > 0}
					<ChevronRightIcon class="size-3.5" />
				{/if}
				{#if crumb.href}
					<a href={crumb.href} class="hover:text-foreground">{crumb.label}</a>
				{:else}
					<span class="text-foreground">{crumb.label}</span>
				{/if}
			{/each}
		</nav>
	{/if}
	<div class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
		<div class="min-w-0">
			<h1 class="truncate text-2xl font-semibold tracking-tight">{title}</h1>
			{#if description}
				<p class="mt-1 text-sm text-muted-foreground">{description}</p>
			{/if}
		</div>
		{#if actions}
			<div class="flex shrink-0 flex-wrap gap-2">
				{@render actions()}
			</div>
		{/if}
	</div>
</div>
