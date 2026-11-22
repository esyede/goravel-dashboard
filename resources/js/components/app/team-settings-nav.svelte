<script>
	import { t } from "svelte-i18n";

	// Cross-links the team settings pages to each other (general/members/api);
	// switching must not depend on the sidebar.
	let { team, active } = $props();

	const items = $derived([
		{ key: "general", href: `/teams/${team.id}/settings/general`, label: "team.settings.general.title" },
		{ key: "members", href: `/teams/${team.id}/settings/members`, label: "team.members.title" },
		...(team.isOwner || team.permissions?.manage_settings
			? [{ key: "api", href: `/teams/${team.id}/settings/api`, label: "team.settings.api.title" }]
			: []),
	]);
</script>

<nav class="flex flex-wrap items-center gap-1 border-b">
	{#each items as item (item.key)}
		<a
			href={item.href}
			aria-current={item.key === active ? "page" : undefined}
			class="-mb-px border-b-2 px-3 py-2 text-sm transition-colors {item.key === active
				? 'border-primary font-medium text-foreground'
				: 'border-transparent text-muted-foreground hover:text-foreground'}"
		>
			{$t(item.label)}
		</a>
	{/each}
</nav>
