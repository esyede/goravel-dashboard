<script>
	import Frame from "@/components/app/frame.svelte";

	// One settings group: title + help text in the frame header, the controls in
	// the panel, optional footer for the submit button.
	let { title, description = "", danger = false, footer = undefined, children } = $props();
</script>

<Frame {title} {description} {footer} tone={danger ? "danger" : "default"}>
	<div class="max-w-2xl">
		{@render children()}
	</div>
</Frame>
