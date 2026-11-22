<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import PageHeader from "@/components/app/page-header.svelte";
	import Panel from "@/components/app/panel.svelte";
	import CheckCheckIcon from "@lucide/svelte/icons/check-check";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";

	let { inbox = [] } = $props();

	const unread = $derived(inbox.filter((item) => !item.read).length);

	function open(notification) {
		// The read endpoint follows data.url when present (deep link).
		router.post(`/notifications/${notification.id}/read`);
	}

	function markAll() {
		router.post("/notifications/read-all", {}, { preserveScroll: true });
	}
</script>

<PageHeader title={$t("notifications.title")} description={$t("notifications.subtitle")}>
	{#snippet actions()}
		{#if unread > 0}
			<Button variant="outline" onclick={markAll}>
				<CheckCheckIcon />
				{$t("notifications.mark_all")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<Panel flush>
	{#if inbox.length === 0}
		<p class="px-4 py-10 text-sm text-muted-foreground">{$t("notifications.empty")}</p>
	{:else}
		<ul>
			{#each inbox as item (item.id)}
				<li class="border-b last:border-0">
					<button
						type="button"
						class="grid w-full grid-cols-[0.5rem_minmax(0,1fr)_auto_auto] items-baseline gap-3 px-4 py-3 text-left transition-colors hover:bg-muted/40"
						onclick={() => open(item)}
					>
						<span class="size-2 rounded-full {item.read ? '' : 'bg-primary'}" aria-hidden="true"></span>
						<span class="min-w-0">
							<span class="block truncate text-sm {item.read ? 'text-muted-foreground' : 'font-medium'}">{item.title}</span>
							<span class="block truncate text-sm text-muted-foreground">{item.body}</span>
						</span>
						<time class="text-xs whitespace-nowrap text-muted-foreground tabular-nums">{item.createdAt}</time>
						{#if item.data?.url}
							<ChevronRightIcon class="size-4 shrink-0 text-muted-foreground" />
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</Panel>
