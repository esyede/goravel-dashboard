<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";

	// Shared body of the branded error pages (M5-2).
	let { code, title, body, auth = null, showBack = true } = $props();

	const signedIn = $derived(Boolean(auth && auth.user));
</script>

<div class="mx-auto flex max-w-md flex-col items-center px-6 py-12 text-center">
	<p class="bg-gradient-to-b from-primary to-primary/40 bg-clip-text text-7xl font-bold tracking-tight text-transparent">
		{code}
	</p>
	<h1 class="mt-4 text-xl font-semibold">{title}</h1>
	<p class="mt-2 text-sm text-muted-foreground">{body}</p>
	{#if showBack}
		<Button class="mt-8" href={signedIn ? "/dashboard" : "/"}>
			{signedIn ? $t("app.errors.back_dashboard") : $t("app.errors.back_home")}
		</Button>
	{/if}
</div>
