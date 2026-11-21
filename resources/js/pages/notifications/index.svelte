<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import PageHeader from "@/components/app/page-header.svelte";
	import BellIcon from "@lucide/svelte/icons/bell";
	import CheckCheckIcon from "@lucide/svelte/icons/check-check";

	let { inbox = [] } = $props();

	const hasUnread = $derived(inbox.some((item) => !item.read));

	function open(notification) {
		router.post(`/notifications/${notification.id}/read`);
	}

	function markAll() {
		router.post("/notifications/read-all", {}, { preserveScroll: true });
	}
</script>

<PageHeader title={$t("notifications.title")} description={$t("notifications.subtitle")}>
	{#snippet actions()}
		{#if hasUnread}
			<Button variant="outline" onclick={markAll}>
				<CheckCheckIcon />
				{$t("notifications.mark_all")}
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<Card.Root class="max-w-3xl py-0">
	{#if inbox.length === 0}
		<div class="flex flex-col items-center gap-3 py-12 text-center">
			<div class="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
				<BellIcon class="size-6" />
			</div>
			<p class="text-sm text-muted-foreground">{$t("notifications.empty")}</p>
		</div>
	{:else}
		<ul class="divide-y">
			{#each inbox as item (item.id)}
				<li>
					<button
						type="button"
						class="flex w-full items-start gap-3 px-6 py-4 text-left transition-colors hover:bg-muted/50 {item.read
							? ''
							: 'bg-primary/5'}"
						onclick={() => open(item)}
					>
						<span class="mt-1.5 size-2 shrink-0 rounded-full {item.read ? '' : 'bg-primary'}"></span>
						<div class="min-w-0 flex-1">
							<p class="text-sm {item.read ? '' : 'font-medium'}">{item.title}</p>
							<p class="text-sm text-muted-foreground">{item.body}</p>
							<p class="mt-1 text-xs text-muted-foreground tabular-nums">{item.createdAt}</p>
						</div>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</Card.Root>
