<script>
	import { t } from "svelte-i18n";
</script>

<div class="mx-auto max-w-md py-10 text-center">
	<p class="text-5xl font-bold">503</p>
	<h1 class="mt-4 text-xl font-semibold">{$t("app.errors.maintenance_title")}</h1>
	<p class="mt-2 text-sm text-muted-foreground">{$t("app.errors.maintenance_body")}</p>
</div>
