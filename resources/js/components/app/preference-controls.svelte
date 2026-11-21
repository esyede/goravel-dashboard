<script>
	import { t, locale } from "svelte-i18n";
	import { toggleMode, mode } from "mode-watcher";
	import { Button } from "@/components/ui/button";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import MoonIcon from "@lucide/svelte/icons/moon";
	import SunIcon from "@lucide/svelte/icons/sun";
	import LanguagesIcon from "@lucide/svelte/icons/languages";
	import CheckIcon from "@lucide/svelte/icons/check";

	const locales = [
		{ code: "en", label: "app.locale.en" },
		{ code: "id", label: "app.locale.id" },
	];

	// /locale/{code} stores the choice server-side and redirects back, so it
	// must be a real navigation rather than an Inertia visit.
	function switchLocale(code) {
		window.location.href = `/locale/${code}`;
	}
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button variant="ghost" size="icon-sm" aria-label={$t("app.locale.label")} {...props}>
				<LanguagesIcon />
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end">
		<DropdownMenu.Label>{$t("app.locale.label")}</DropdownMenu.Label>
		{#each locales as item (item.code)}
			<DropdownMenu.Item onclick={() => switchLocale(item.code)}>
				<span class="flex-1">{$t(item.label)}</span>
				{#if $locale === item.code}
					<CheckIcon />
				{/if}
			</DropdownMenu.Item>
		{/each}
	</DropdownMenu.Content>
</DropdownMenu.Root>

<Button variant="ghost" size="icon-sm" onclick={toggleMode} aria-label={$t("app.theme.toggle")}>
	{#if mode.current === "dark"}
		<SunIcon />
	{:else}
		<MoonIcon />
	{/if}
</Button>
