<script>
	import { t } from "svelte-i18n";
	import { cn } from "@/lib/utils.js";

	let { name = "", href = "/dashboard", class: className = "" } = $props();

	const label = $derived(name || $t("app.brand"));
</script>

<a {href} class={cn("flex items-center gap-2 font-semibold tracking-tight", className)}>
	<span
		class="flex size-7 shrink-0 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground"
		aria-hidden="true"
	>
		{label.charAt(0).toUpperCase()}
	</span>
	<span class="truncate">{label}</span>
</a>
