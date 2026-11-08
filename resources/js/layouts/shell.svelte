<script>
	import appLayout from "@/layouts/app.svelte";
	import guestLayout from "@/layouts/guest.svelte";

	let { children, ...props } = $props();

	const Layout = $derived(props.auth && props.auth.user ? appLayout : guestLayout);
</script>

<Layout {...props}>{@render children()}</Layout>
