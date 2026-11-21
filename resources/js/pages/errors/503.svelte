<script>
	import { t } from "svelte-i18n";
	import ErrorView from "@/components/app/error-view.svelte";
</script>

<ErrorView
	code="503"
	title={$t("app.errors.maintenance_title")}
	body={$t("app.errors.maintenance_body")}
	showBack={false}
/>
