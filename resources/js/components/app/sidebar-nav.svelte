<script>
	import { t } from "svelte-i18n";
	import { page } from "@inertiajs/svelte";
	import { cn } from "@/lib/utils.js";
	import { isActive } from "@/lib/navigation";

	// groups: [{ label?, items: [{ href, label, icon, match?, exact?, badge? }] }]
	// match overrides the path used for the active state (defaults to href).
	let { groups = [], onnavigate = () => {} } = $props();
</script>

<nav class="flex flex-col">
	{#each groups as group, index (group.label ?? index)}
		{#if group.items.length > 0}
			<div class="flex flex-col py-1">
				{#if group.label}
					<p class="flex h-8 items-center px-2 text-xs text-muted-foreground">{$t(group.label)}</p>
				{/if}
				<ul class="flex flex-col gap-px">
					{#each group.items as item (item.href)}
						{@const active = isActive(page.url, item.match ?? item.href, item.exact)}
						<li>
							<a
								href={item.href}
								onclick={onnavigate}
								aria-current={active ? "page" : undefined}
								class={cn(
									"flex h-8 items-center gap-2 rounded-md px-2 text-[13px] transition-colors [&_svg]:size-4 [&_svg]:shrink-0",
									active ? "bg-muted font-medium text-foreground" : "text-foreground/80 hover:bg-muted/60 hover:text-foreground",
								)}
							>
								<item.icon class={active ? "" : "text-muted-foreground"} />
								<span class="flex-1 truncate">{$t(item.label)}</span>
								{#if item.badge}
									<span class="flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1 text-[11px] font-medium text-primary-foreground tabular-nums">
										{item.badge}
									</span>
								{/if}
							</a>
						</li>
					{/each}
				</ul>
			</div>
		{/if}
	{/each}
</nav>
