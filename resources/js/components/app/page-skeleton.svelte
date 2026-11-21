<script>
	import { Skeleton } from "@/components/ui/skeleton";

	// Mirrors the real page shapes: dashboard = KpiCard grid + panel,
	// table = Panel flush with bordered rows, form = label + input grid,
	// detail = text panel + definition list panel.
	let { variant = "generic" } = $props();
</script>

{#if variant === "dashboard"}
	<div class="flex items-center justify-between">
		<Skeleton class="h-7 w-56" />
		<div class="flex gap-2">
			<Skeleton class="h-8 w-24" />
			<Skeleton class="h-8 w-28" />
		</div>
	</div>
	<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
		{#each Array(4) as _}
			<div class="flex flex-col gap-2 rounded-lg border bg-card p-4">
				<Skeleton class="h-3.5 w-20" />
				<Skeleton class="h-7 w-28" />
			</div>
		{/each}
	</div>
	<div class="flex flex-col rounded-lg border bg-card">
		<div class="flex min-h-12 items-center border-b px-4 py-2">
			<Skeleton class="h-4 w-32" />
		</div>
		<div class="flex flex-col gap-3 p-4">
			<Skeleton class="h-4 w-full" />
			<Skeleton class="h-4 w-3/4" />
			<Skeleton class="h-4 w-1/2" />
		</div>
	</div>
{:else if variant === "table"}
	<div class="flex items-center justify-between">
		<Skeleton class="h-7 w-48" />
		<Skeleton class="h-8 w-28" />
	</div>
	<div class="flex flex-col overflow-hidden rounded-lg border bg-card">
		<div class="flex items-center gap-4 border-b px-4 py-2.5">
			<Skeleton class="h-3.5 w-28" />
			<Skeleton class="hidden h-3.5 w-40 md:block" />
			<Skeleton class="ml-auto h-3.5 w-14" />
		</div>
		{#each Array(6) as _}
			<div class="flex items-center gap-4 border-b px-4 py-3 last:border-0">
				<Skeleton class="h-4 w-36" />
				<Skeleton class="hidden h-4 flex-1 md:block" />
				<Skeleton class="ml-auto h-4 w-12" />
			</div>
		{/each}
	</div>
{:else if variant === "form"}
	<div class="flex items-center justify-between">
		<Skeleton class="h-7 w-44" />
	</div>
	<div class="flex max-w-md flex-col rounded-lg border bg-card">
		<div class="flex min-h-12 items-center border-b px-4 py-2">
			<Skeleton class="h-4 w-28" />
		</div>
		<div class="flex flex-col gap-3 p-4">
			{#each Array(3) as _}
				<div class="flex flex-col gap-1.5">
					<Skeleton class="h-3.5 w-24" />
					<Skeleton class="h-9 w-full rounded-md" />
				</div>
			{/each}
			<Skeleton class="mt-1 h-8 w-20" />
		</div>
	</div>
{:else if variant === "detail"}
	<div class="flex items-center justify-between">
		<Skeleton class="h-7 w-48" />
		<Skeleton class="h-5 w-16 rounded-full" />
	</div>
	<div class="flex flex-col rounded-lg border bg-card">
		<div class="flex min-h-12 items-center border-b px-4 py-2">
			<Skeleton class="h-4 w-32" />
		</div>
		<div class="flex flex-col gap-3 p-4">
			<Skeleton class="h-4 w-full" />
			<Skeleton class="h-4 w-2/3" />
		</div>
	</div>
	<div class="flex flex-col rounded-lg border bg-card">
		<div class="flex min-h-12 items-center border-b px-4 py-2">
			<Skeleton class="h-4 w-24" />
		</div>
		<div class="flex flex-col gap-3 p-4">
			{#each Array(3) as _}
				<div class="flex items-center gap-4">
					<Skeleton class="h-4 w-24" />
					<Skeleton class="h-4 w-40" />
				</div>
			{/each}
		</div>
	</div>
{:else}
	<div class="flex items-center justify-between">
		<Skeleton class="h-7 w-48" />
	</div>
	<Skeleton class="h-40 rounded-lg" />
	<Skeleton class="h-40 rounded-lg" />
{/if}
