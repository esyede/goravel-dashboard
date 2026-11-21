<script>
	import { t } from "svelte-i18n";
	import { ModeWatcher } from "mode-watcher";
	import { toast } from "svelte-sonner";
	import { Toaster } from "@/components/ui/sonner";

	let { flash = {} } = $props();

	// Toast each flash exactly once per response (M5-2, §9).
	let lastFlash = $state(undefined);
	$effect(() => {
		if (flash === lastFlash || (!flash?.success && !flash?.error)) {
			return;
		}
		lastFlash = flash;
		if (flash.success) {
			toast.success($t(flash.success));
		} else {
			toast.error($t(flash.error));
		}
	});
</script>

<ModeWatcher defaultMode="dark" />
<Toaster position="top-right" />
