<script>
	import { t } from "svelte-i18n";
	import { cn } from "@/lib/utils.js";

	let { name = "", href = "/dashboard", class: className = "" } = $props();

	const label = $derived(name || $t("app.brand"));
</script>

<a {href} class={cn("flex items-center gap-2 text-sm font-semibold", className)}>
	<span
		class="flex size-6 shrink-0 items-center justify-center rounded bg-foreground text-xs font-bold text-background"
		aria-hidden="true"
	>
		{label.charAt(0).toUpperCase()}
	</span>
	<span class="truncate">{label}</span>
</a>
