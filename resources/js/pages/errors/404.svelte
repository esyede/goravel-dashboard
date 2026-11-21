<script>
	import { t } from "svelte-i18n";
	import ErrorView from "@/components/app/error-view.svelte";

	let { auth } = $props();
</script>

<ErrorView code="404" title={$t("app.errors.not_found_title")} body={$t("app.errors.not_found_body")} {auth} />
