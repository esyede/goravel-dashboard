<script>
	import LogViewer from "@/components/admin/log-viewer.svelte";

	let { files = [], query = "", results = [], limit = 300 } = $props();
</script>

<LogViewer {files} {query} results={results ?? []} {limit} />
