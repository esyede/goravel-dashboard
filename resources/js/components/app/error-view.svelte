<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";
	import PageTitle from "@/components/app/page-title.svelte";

	// Shared body of the branded error pages (M5-2).
	let { code, title, body, auth = null, showBack = true } = $props();

	const signedIn = $derived(Boolean(auth && auth.user));
</script>

<PageTitle {title} />

<div class="flex max-w-md flex-col items-start px-2 py-16">
	<p class="font-mono text-sm text-muted-foreground">{code}</p>
	<h1 class="mt-2 text-xl font-semibold">{title}</h1>
	<p class="mt-2 text-sm text-muted-foreground">{body}</p>
	{#if showBack}
		<Button class="mt-6" variant="outline" href={signedIn ? "/dashboard" : "/"}>
			{signedIn ? $t("app.errors.back_dashboard") : $t("app.errors.back_home")}
		</Button>
	{/if}
</div>
