<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import BellIcon from "@lucide/svelte/icons/bell";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";

	let { notifications = { unread: 0, latest: [] } } = $props();

	function open(notification) {
		// The read endpoint follows data.url when present (deep link).
		router.post(`/notifications/${notification.id}/read`);
	}
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button variant="ghost" size="icon-sm" class="relative" {...props} aria-label={$t("notifications.bell")}>
				<BellIcon />
				{#if notifications.unread > 0}
					<Badge variant="destructive" class="absolute -top-1 -right-1 px-1.5 text-xs">
						{notifications.unread}
					</Badge>
				{/if}
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-80">
		<DropdownMenu.Label>{$t("notifications.title")}</DropdownMenu.Label>
		{#each notifications.latest as item (item.id)}
			<DropdownMenu.Item onclick={() => open(item)}>
				<div class="flex w-full items-start gap-2">
					{#if !item.read}
						<span class="mt-1.5 size-2 shrink-0 rounded-full bg-primary"></span>
					{/if}
					<div class="min-w-0">
						<p class="font-medium">{item.title}</p>
						<p class="truncate text-xs text-muted-foreground">{item.body}</p>
					</div>
					{#if item.data?.url}
						<ChevronRightIcon class="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
					{/if}
				</div>
			</DropdownMenu.Item>
		{/each}
		{#if notifications.latest.length === 0}
			<DropdownMenu.Item disabled>{$t("notifications.empty")}</DropdownMenu.Item>
		{/if}
		<DropdownMenu.Separator />
		<DropdownMenu.Item onclick={() => router.visit("/notifications")}>
			{$t("notifications.view_all")}
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
