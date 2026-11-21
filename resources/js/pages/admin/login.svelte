<script>
	import MagicLinkForm from "@/components/app/magic-link-form.svelte";

	let { errors = {}, flash = {} } = $props();
</script>

<MagicLinkForm action="/admin/login/magic-link" prefix="admin.login" {errors} {flash} />
