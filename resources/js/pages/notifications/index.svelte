<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";

	let { inbox = [] } = $props();

	const hasUnread = $derived(inbox.some((item) => !item.read));

	function open(notification) {
		router.post(`/notifications/${notification.id}/read`);
	}

	function markAll() {
		router.post("/notifications/read-all");
	}
</script>

<div class="flex items-start justify-between gap-4">
	<div>
		<h1 class="text-2xl font-semibold">{$t("notifications.title")}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{$t("notifications.subtitle")}</p>
	</div>
	{#if hasUnread}
		<Button variant="outline" onclick={markAll}>{$t("notifications.mark_all")}</Button>
	{/if}
</div>

<Card.Root class="mt-6">
	<Card.Content>
		{#if inbox.length === 0}
			<p class="py-8 text-center text-sm text-muted-foreground">{$t("notifications.empty")}</p>
		{:else}
			<ul class="divide-y">
				{#each inbox as item (item.id)}
					<li>
						<button
							type="button"
							class="flex w-full items-start gap-3 py-3 text-left hover:bg-muted/50"
							onclick={() => open(item)}
						>
							{#if !item.read}
								<span class="mt-1.5 size-2 shrink-0 rounded-full bg-primary"></span>
							{:else}
								<span class="mt-1.5 size-2 shrink-0"></span>
							{/if}
							<div class="min-w-0 flex-1">
								<p class="font-medium">{item.title}</p>
								<p class="text-sm text-muted-foreground">{item.body}</p>
								<p class="mt-1 text-xs text-muted-foreground">{item.createdAt}</p>
							</div>
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	</Card.Content>
</Card.Root>
