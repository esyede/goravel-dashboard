<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import * as Sheet from "@/components/ui/sheet";
	import MenuIcon from "@lucide/svelte/icons/menu";
	import Brand from "@/components/app/brand.svelte";
	import SidebarNav from "@/components/app/sidebar-nav.svelte";

	// Sidebar layout shared by the member app and the admin panel: a fixed
	// sidebar on desktop, a slide-in sheet on small screens.
	let {
		appName = "",
		brandHref = "/dashboard",
		groups = [],
		banner = undefined,
		sidebarTop = undefined,
		sidebarFooter = undefined,
		actions = undefined,
		children,
	} = $props();

	let mobileOpen = $state(false);
</script>

{#snippet sidebar(onnavigate)}
	<div class="flex h-14 shrink-0 items-center border-b px-4">
		<Brand name={appName} href={brandHref} />
	</div>
	<div class="flex flex-1 flex-col gap-6 overflow-y-auto p-3">
		{#if sidebarTop}
			{@render sidebarTop()}
		{/if}
		<SidebarNav {groups} {onnavigate} />
	</div>
	{#if sidebarFooter}
		<div class="border-t p-3">
			{@render sidebarFooter()}
		</div>
	{/if}
{/snippet}

<div class="min-h-screen bg-background text-foreground">
	{#if banner}
		{@render banner()}
	{/if}

	<aside class="fixed inset-y-0 left-0 z-30 hidden w-64 flex-col border-r bg-sidebar lg:flex">
		{@render sidebar(() => {})}
	</aside>

	<div class="flex min-h-screen flex-col lg:pl-64">
		<header
			class="sticky top-0 z-20 flex h-14 items-center gap-2 border-b bg-background/80 px-4 backdrop-blur supports-[backdrop-filter]:bg-background/60 sm:px-6"
		>
			<Sheet.Root bind:open={mobileOpen}>
				<Sheet.Trigger>
					{#snippet child({ props })}
						<Button variant="ghost" size="icon" class="-ml-2 lg:hidden" aria-label={$t("app.nav.open_menu")} {...props}>
							<MenuIcon />
						</Button>
					{/snippet}
				</Sheet.Trigger>
				<Sheet.Content side="left" class="w-72 gap-0 bg-sidebar p-0">
					<Sheet.Title class="sr-only">{$t("app.nav.open_menu")}</Sheet.Title>
					<div class="flex h-full flex-col">
						{@render sidebar(() => (mobileOpen = false))}
					</div>
				</Sheet.Content>
			</Sheet.Root>

			<Brand name={appName} href={brandHref} class="lg:hidden" />

			<div class="flex flex-1 items-center justify-end gap-1">
				{#if actions}
					{@render actions()}
				{/if}
			</div>
		</header>

		<main class="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6 lg:py-8">
			{@render children()}
		</main>
	</div>
</div>
