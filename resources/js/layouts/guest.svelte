<script>
	import { t } from "svelte-i18n";
	import * as Card from "@/components/ui/card";
	import Brand from "@/components/app/brand.svelte";
	import FlashToasts from "@/components/app/flash-toasts.svelte";
	import PreferenceControls from "@/components/app/preference-controls.svelte";

	let { children, wide = false, appName = "" } = $props();
</script>

<FlashToasts />

<div class="relative flex min-h-screen flex-col overflow-hidden bg-muted/40 text-foreground">
	<div
		class="pointer-events-none absolute inset-x-0 -top-40 h-80 bg-[radial-gradient(ellipse_at_center,var(--color-primary)_0%,transparent_70%)] opacity-15"
		aria-hidden="true"
	></div>

	<header class="relative flex items-center justify-between px-4 py-4 sm:px-6">
		<Brand name={appName} href="/" />
		<div class="flex items-center gap-1">
			<PreferenceControls />
		</div>
	</header>

	<main class="relative flex flex-1 items-center justify-center px-4 py-8">
		<Card.Root class={wide ? "w-full max-w-3xl" : "w-full max-w-md shadow-lg"}>
			{@render children()}
		</Card.Root>
	</main>

	<footer class="relative flex justify-center gap-4 py-6 text-sm text-muted-foreground">
		<a href="/terms" class="hover:text-foreground">{$t("app.footer.terms")}</a>
		<a href="/privacy" class="hover:text-foreground">{$t("app.footer.privacy")}</a>
	</footer>
</div>
