<script>
	import { t } from "svelte-i18n";
	import { page, router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Sheet from "@/components/ui/sheet";
	import MenuIcon from "@lucide/svelte/icons/menu";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import SidebarNav from "@/components/app/sidebar-nav.svelte";
	import PageSkeleton from "@/components/app/page-skeleton.svelte";
	import { isActive } from "@/lib/navigation";
	import { skeletonVariant } from "@/lib/page-skeletons.js";
	import { pageMeta } from "@/lib/page-meta.svelte.js";

	// Floating sidebar + inset content panel (shadcn sidebar "floating"/"inset").
	// The page scrolls inside the panel; the panel header carries breadcrumbs
	// and global actions.
	let {
		groups = [],
		banner = undefined,
		brand,
		userMenu = undefined,
		actions = undefined,
		children,
	} = $props();

	let mobileOpen = $state(false);

	// Content skeleton while navigating to another page. GET visits to a new
	// pathname only: form submits keep the current page and reloads/partial
	// loads refresh in place. The path picks the skeleton shape.
	let visitPath = $state("");
	$effect(() => {
		const offStart = router.on("start", (event) => {
			const visit = event.detail.visit;
			const path = new URL(visit.url, location.origin).pathname;
			visitPath =
				visit.method === "get" && !visit.async && path !== new URL(page.url, location.origin).pathname ? path : "";
		});
		const offFinish = router.on("finish", () => (visitPath = ""));

		return () => {
			offStart();
			offFinish();
		};
	});

	const navCrumbs = $derived.by(() => {
		for (const group of groups) {
			for (const item of group.items) {
				if (isActive(page.url, item.match ?? item.href, item.exact)) {
					return [{ label: $t(group.label) }, { label: $t(item.label), href: item.href }];
				}
			}
		}
		return [];
	});
	const crumbs = $derived(pageMeta.crumbs.length ? pageMeta.crumbs : navCrumbs);
</script>

{#snippet sidebar(onnavigate)}
	<div class="flex h-12 shrink-0 items-center px-2">
		{@render brand()}
	</div>
	<div class="flex min-h-0 flex-1 flex-col overflow-y-auto px-2 py-1">
		<SidebarNav {groups} {onnavigate} />
	</div>
	{#if userMenu}
		<div class="shrink-0 p-2">
			{@render userMenu()}
		</div>
	{/if}
{/snippet}

<div class="flex h-svh w-full overflow-hidden bg-muted text-foreground dark:bg-black">
	<aside class="hidden w-64 shrink-0 p-2 md:flex">
		<div class="flex size-full flex-col rounded-lg bg-background shadow-sm ring-1 ring-border">
			{@render sidebar(() => {})}
		</div>
	</aside>

	<div class="m-2 flex min-w-0 flex-1 flex-col overflow-hidden rounded-lg bg-background shadow-sm ring-1 ring-border md:ml-0">
		{#if banner}
			{@render banner()}
		{/if}
		<header class="sticky top-0 z-10 flex h-12 shrink-0 items-center gap-2 border-b bg-background/70 px-4 backdrop-blur-md">
			<Sheet.Root bind:open={mobileOpen}>
				<Sheet.Trigger>
					{#snippet child({ props })}
						<Button variant="ghost" size="icon-sm" class="-ml-1.5 md:hidden" aria-label={$t("app.nav.open_menu")} {...props}>
							<MenuIcon />
						</Button>
					{/snippet}
				</Sheet.Trigger>
				<Sheet.Content side="left" class="w-72 gap-0 p-0" showCloseButton={false}>
					<Sheet.Title class="sr-only">{$t("app.nav.open_menu")}</Sheet.Title>
					<div class="flex h-full flex-col">
						{@render sidebar(() => (mobileOpen = false))}
					</div>
				</Sheet.Content>
			</Sheet.Root>

			<nav class="flex min-w-0 flex-1 items-center gap-1.5 text-sm" aria-label="Breadcrumb">
				{#each crumbs as crumb, index (index)}
					{#if index > 0}
						<ChevronRightIcon class="size-3.5 shrink-0 text-muted-foreground" />
					{/if}
					{#if index === crumbs.length - 1}
						<span class="truncate text-foreground">{crumb.label}</span>
					{:else if crumb.href}
						<a href={crumb.href} class="truncate text-muted-foreground hover:text-foreground">{crumb.label}</a>
					{:else}
						<span class="truncate text-muted-foreground">{crumb.label}</span>
					{/if}
				{/each}
			</nav>

			<div class="flex shrink-0 items-center gap-0.5">
				{#if actions}
					{@render actions()}
				{/if}
			</div>
		</header>

		<main class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
			{#if visitPath}
				<PageSkeleton variant={skeletonVariant(visitPath)} />
			{/if}
			<!-- Hidden, not unmounted: a failed or cancelled visit brings the
			     page back with its state (typed input) intact. -->
			<div class={visitPath ? "hidden" : "contents"}>
				{@render children()}
			</div>
		</main>
	</div>
</div>
