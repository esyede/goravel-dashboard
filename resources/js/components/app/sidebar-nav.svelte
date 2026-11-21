<script>
	import { t } from "svelte-i18n";
	import { page } from "@inertiajs/svelte";
	import { cn } from "@/lib/utils.js";
	import { isActive } from "@/lib/navigation";

	// groups: [{ label?, items: [{ href, label, icon, match?, exact?, badge? }] }]
	// match overrides the path used for the active state (defaults to href).
	let { groups = [], onnavigate = () => {} } = $props();
</script>

<nav class="flex flex-col gap-6">
	{#each groups as group, index (group.label ?? index)}
		{#if group.items.length > 0}
			<div class="flex flex-col gap-1">
				{#if group.label}
					<p class="px-3 pb-1 text-xs font-medium tracking-wide text-muted-foreground uppercase">
						{$t(group.label)}
					</p>
				{/if}
				{#each group.items as item (item.href)}
					{@const active = isActive(page.url, item.match ?? item.href, item.exact)}
					<a
						href={item.href}
						onclick={onnavigate}
						aria-current={active ? "page" : undefined}
						class={cn(
							"flex items-center gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors",
							active
								? "bg-primary/10 text-primary"
								: "text-muted-foreground hover:bg-muted hover:text-foreground",
						)}
					>
						<item.icon class="size-4 shrink-0" />
						<span class="flex-1 truncate">{$t(item.label)}</span>
						{#if item.badge}
							<span
								class="min-w-5 rounded-full bg-primary px-1.5 text-center text-xs leading-5 text-primary-foreground"
							>
								{item.badge}
							</span>
						{/if}
					</a>
				{/each}
			</div>
		{/if}
	{/each}
</nav>
