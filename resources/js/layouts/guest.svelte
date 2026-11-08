<script>
	import { t } from "svelte-i18n";
	import { ModeWatcher, toggleMode, mode } from "mode-watcher";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import { Toaster } from "@/components/ui/sonner";
	import MoonIcon from "@lucide/svelte/icons/moon";
	import SunIcon from "@lucide/svelte/icons/sun";
	import ChevronDownIcon from "@lucide/svelte/icons/chevron-down";

	let { children, wide = false } = $props();

	const locales = [
		{ code: "en", label: "app.locale.en" },
		{ code: "id", label: "app.locale.id" },
	];

	function switchLocale(code) {
		window.location.href = `/locale/${code}`;
	}
</script>

<ModeWatcher />
<Toaster />

<div class="flex min-h-screen flex-col bg-background text-foreground">
	<div class="flex justify-end gap-2 p-4">
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button variant="ghost" size="sm" {...props}>
						{$t("app.locale.label")}
						<ChevronDownIcon />
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end">
				{#each locales as item (item.code)}
					<DropdownMenu.Item onclick={() => switchLocale(item.code)}>
						{$t(item.label)}
					</DropdownMenu.Item>
				{/each}
			</DropdownMenu.Content>
		</DropdownMenu.Root>

		<Button variant="ghost" size="icon" onclick={toggleMode} aria-label={$t("app.theme.toggle")}>
			{#if mode.current === "light"}
				<MoonIcon />
			{:else}
				<SunIcon />
			{/if}
		</Button>
	</div>

	<div class="flex flex-1 items-center justify-center px-4 pb-16">
		<Card.Root class={wide ? "w-full max-w-2xl" : "w-full max-w-sm"}>
			{@render children()}
		</Card.Root>
	</div>

	<footer class="flex justify-center gap-4 border-t py-4 text-sm text-muted-foreground">
		<a href="/terms" class="hover:underline">{$t("app.footer.terms")}</a>
		<a href="/privacy" class="hover:underline">{$t("app.footer.privacy")}</a>
	</footer>
</div>
