<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import EyeIcon from "@lucide/svelte/icons/eye";

	let { auth, impersonation } = $props();

	function exit() {
		router.post("/impersonation/exit");
	}
</script>

<div class="sticky top-0 z-50 flex items-center gap-3 border-b bg-amber-500/15 px-4 py-2 text-sm backdrop-blur">
	<EyeIcon class="size-4 shrink-0" />
	<span class="flex-1">
		{$t("impersonation.banner", {
			values: { user: auth.user.name || auth.user.email, admin: impersonation.adminName },
		})}
	</span>
	<Button size="sm" variant="outline" onclick={exit}>{$t("impersonation.exit")}</Button>
</div>
