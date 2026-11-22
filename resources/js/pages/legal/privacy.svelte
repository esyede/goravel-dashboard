<script module>
	export const layout = { wide: true };
</script>

<script>
	import { t } from "svelte-i18n";
	import PageTitle from "@/components/app/page-title.svelte";

	let { content = "" } = $props();
</script>

<PageTitle title={$t("app.footer.privacy")} />

<article class="legal-content px-6 py-8 sm:px-10">
	{@html content}
</article>
