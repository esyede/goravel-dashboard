<script>
	import Frame from "@/components/app/frame.svelte";

	// Generic content block used across pages — a Frame with an optional
	// header. Kept as its own name so pages read "panel of rows".
	let { title = "", description = "", icon = undefined, actions = undefined, footer = undefined, flush = false, class: className = "", children } = $props();
</script>

<Frame {title} {description} {icon} {actions} {footer} {flush} class={className}>
	{@render children()}
</Frame>
