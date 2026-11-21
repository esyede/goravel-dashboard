<script>
	import { t } from "svelte-i18n";
	import * as Card from "@/components/ui/card";
	import Brand from "@/components/app/brand.svelte";
	import FlashToasts from "@/components/app/flash-toasts.svelte";
	import PreferenceControls from "@/components/app/preference-controls.svelte";

	let { children, wide = false, appName = "" } = $props();
</script>

<FlashToasts />

<div class="flex min-h-screen flex-col bg-muted/40 text-foreground">
	<header class="flex items-center justify-between px-4 py-4 sm:px-6">
		<Brand name={appName} href="/" />
		<div class="flex items-center gap-1">
			<PreferenceControls />
		</div>
	</header>

	<main class="flex flex-1 items-center justify-center px-4 py-8">
		<Card.Root class={wide ? "w-full max-w-3xl" : "w-full max-w-sm"}>
			{@render children()}
		</Card.Root>
	</main>

	<footer class="flex justify-center gap-4 py-6 text-sm text-muted-foreground">
		<a href="/terms" class="hover:text-foreground">{$t("app.footer.terms")}</a>
		<a href="/privacy" class="hover:text-foreground">{$t("app.footer.privacy")}</a>
	</footer>
</div>
