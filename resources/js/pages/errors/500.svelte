<script>
	import { t } from "svelte-i18n";
	import ErrorView from "@/components/app/error-view.svelte";

	let { auth } = $props();
</script>

<ErrorView code="500" title={$t("app.errors.server_title")} body={$t("app.errors.server_body")} {auth} />
