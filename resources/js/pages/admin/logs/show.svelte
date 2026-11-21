<script>
	import LogViewer from "@/components/admin/log-viewer.svelte";

	let { files = [], file, log = null, levels = [], query = "" } = $props();
</script>

<LogViewer {files} {file} {log} levels={levels ?? []} {query} />
