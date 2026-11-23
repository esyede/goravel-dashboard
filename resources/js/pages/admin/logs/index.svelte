<script>
	import LogViewer from "@/components/admin/log-viewer.svelte";

	let { files = [], query = "", searchPage = null, limit = 300 } = $props();
</script>

<LogViewer {files} {query} {searchPage} {limit} />
