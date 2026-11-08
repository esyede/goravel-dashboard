<script>
	import { t } from "svelte-i18n";
	import { Button } from "@/components/ui/button";

	let { auth } = $props();

	const signedIn = $derived(Boolean(auth && auth.user));
</script>

<div class="mx-auto max-w-md py-10 text-center">
	<p class="text-5xl font-bold">403</p>
	<h1 class="mt-4 text-xl font-semibold">{$t("app.errors.forbidden_title")}</h1>
	<p class="mt-2 text-sm text-muted-foreground">{$t("app.errors.forbidden_body")}</p>
	<Button class="mt-6" href={signedIn ? "/dashboard" : "/"}>
		{signedIn ? $t("app.errors.back_dashboard") : $t("app.errors.back_home")}
	</Button>
</div>
