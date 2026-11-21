<script>
	import * as DropdownMenu from "@/components/ui/dropdown-menu";
	import ChevronsUpDownIcon from "@lucide/svelte/icons/chevrons-up-down";

	// Sidebar footer account switcher: avatar · name · email, opens upward.
	// items: [{ label, icon, onSelect, separatorBefore? }]
	let { name, email, initials = "", icon = undefined, items = [] } = $props();
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<button
				type="button"
				class="flex w-full items-center gap-2 rounded-md p-2 text-left transition-colors hover:bg-muted data-[state=open]:bg-muted"
				{...props}
			>
				<span class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-xs font-semibold ring-1 ring-border">
					{#if icon}
						{@const Icon = icon}
						<Icon class="size-4" />
					{:else}
						{initials}
					{/if}
				</span>
				<span class="grid min-w-0 flex-1 leading-tight">
					<span class="truncate text-sm font-medium">{name}</span>
					<span class="truncate text-xs text-muted-foreground">{email}</span>
				</span>
				<ChevronsUpDownIcon class="size-4 shrink-0 text-muted-foreground" />
			</button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content side="top" align="start" class="w-(--bits-dropdown-menu-anchor-width) min-w-56">
		<DropdownMenu.Label class="font-normal">
			<p class="truncate text-sm font-medium">{name}</p>
			<p class="truncate text-xs text-muted-foreground">{email}</p>
		</DropdownMenu.Label>
		{#each items as item (item.label)}
			{#if item.separatorBefore}
				<DropdownMenu.Separator />
			{/if}
			<DropdownMenu.Item onclick={item.onSelect}>
				<item.icon />
				{item.label}
			</DropdownMenu.Item>
		{/each}
	</DropdownMenu.Content>
</DropdownMenu.Root>
