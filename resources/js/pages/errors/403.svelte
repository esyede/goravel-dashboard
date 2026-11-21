<script>
	import { t } from "svelte-i18n";
	import ErrorView from "@/components/app/error-view.svelte";

	let { auth } = $props();
</script>

<ErrorView code="403" title={$t("app.errors.forbidden_title")} body={$t("app.errors.forbidden_body")} {auth} />
