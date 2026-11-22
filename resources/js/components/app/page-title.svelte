<script>
	import { page } from "@inertiajs/svelte";
	import { t } from "svelte-i18n";

	// Keeps the browser tab title in sync with the open page.
	let { title = "" } = $props();

	const brand = $derived(page.props.appName || $t("app.brand"));
</script>

<svelte:head>
	<title>{title ? `${title} · ${brand}` : brand}</title>
</svelte:head>
