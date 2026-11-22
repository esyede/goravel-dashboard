<script>
	import { t } from "svelte-i18n";
	import TwoFactorPage from "@/components/app/two-factor-page.svelte";

	let { twoFactor = { confirmed: false }, flash = {} } = $props();
</script>

<TwoFactorPage
	{twoFactor}
	{flash}
	base="/admin/settings/two-factor"
	breadcrumbs={[{ label: $t("admin.settings.title"), href: "/admin/settings" }, { label: $t("settings.two_factor.title") }]}
/>
