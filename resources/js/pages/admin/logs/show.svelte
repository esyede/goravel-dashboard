<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import * as Card from "@/components/ui/card";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import RefreshIcon from "@lucide/svelte/icons/refresh-cw";
	import SearchIcon from "@lucide/svelte/icons/search";

	let { file, content, query = "", matches = [] } = $props();

	// svelte-ignore state_referenced_locally
	let search = $state(query);

	function searchFile(event) {
		event.preventDefault();
		router.get(`/admin/logs/${file}`, search ? { q: search } : {}, { preserveState: true, preserveScroll: true });
	}

	// "follow" is a manual refresh (M8-3).
	function follow() {
		router.get(`/admin/logs/${file}`, search ? { q: search } : {}, { preserveState: true, preserveScroll: true });
	}
</script>

<nav class="mb-4 flex items-center gap-1 text-sm text-muted-foreground">
	<a href="/admin/logs" class="hover:underline">{$t("admin.logs.title")}</a>
	<ChevronRightIcon class="size-4" />
	<span class="text-foreground">{file}</span>
</nav>

<div class="flex flex-wrap items-center gap-2">
	<div class="flex-1">
		<h1 class="text-2xl font-semibold">{file}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{$t("admin.logs.tail_notice")}</p>
	</div>
	<Button href={`/admin/logs/${file}/download`} variant="outline" download>
		<DownloadIcon />
		{$t("admin.logs.download")}
	</Button>
	<Button variant="outline" onclick={follow}>
		<RefreshIcon />
		{$t("admin.logs.follow")}
	</Button>
</div>

<Card.Root class="mt-6">
	<Card.Header>
		<form onsubmit={searchFile} class="flex items-center gap-2">
			<Input
				type="search"
				name="q"
				placeholder={$t("admin.logs.search_placeholder")}
				bind:value={search}
				class="w-80"
			/>
			<Button type="submit" variant="secondary">
				<SearchIcon />
				{$t("admin.logs.search")}
			</Button>
		</form>
	</Card.Header>
	<Card.Content>
		{#if query && matches.length === 0}
			<p class="mb-3 text-sm text-muted-foreground">{$t("admin.logs.search_empty")}</p>
		{:else if matches.length > 0}
			<div class="mb-3">
				<p class="mb-1 text-sm text-muted-foreground">
					{$t("admin.logs.search_results", { values: { count: matches.length } })}
				</p>
				<pre class="max-h-48 overflow-auto rounded-md bg-muted p-3 text-xs">{matches.join("\n")}</pre>
			</div>
		{/if}
		<pre class="max-h-[32rem] overflow-auto rounded-md bg-muted p-3 text-xs whitespace-pre-wrap">{content}</pre>
	</Card.Content>
</Card.Root>
