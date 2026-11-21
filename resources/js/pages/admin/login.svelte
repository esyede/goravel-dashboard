<script>
	import ShieldIcon from "@lucide/svelte/icons/shield";
	import MagicLinkForm from "@/components/app/magic-link-form.svelte";

	let { errors = {}, flash = {} } = $props();
</script>

<MagicLinkForm action="/admin/login/magic-link" prefix="admin.login" icon={ShieldIcon} {errors} {flash} />
