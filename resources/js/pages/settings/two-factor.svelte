<script>
	import { t } from "svelte-i18n";
	import TwoFactorPage from "@/components/app/two-factor-page.svelte";

	let { twoFactor = { confirmed: false }, flash = {} } = $props();
</script>

<TwoFactorPage
	{twoFactor}
	{flash}
	base="/settings/two-factor"
	breadcrumbs={[{ label: $t("app.account.profile"), href: "/settings/profile" }, { label: $t("settings.two_factor.title") }]}
/>
