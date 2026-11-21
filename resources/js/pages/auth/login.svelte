<script>
	import MagicLinkForm from "@/components/app/magic-link-form.svelte";

	let { errors = {}, flash = {} } = $props();
</script>

<MagicLinkForm action="/login/magic-link" prefix="auth.login" {errors} {flash} />
