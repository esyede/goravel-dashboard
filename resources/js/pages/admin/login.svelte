<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";

	let { errors = {}, flash = {} } = $props();

	let email = $state("");

	function onsubmit(event) {
		event.preventDefault();
		router.post("/admin/login/magic-link", { email });
	}
</script>

{#if flash.success}
	<Card.Header>
		<Card.Title>{$t("admin.login.check_email_title")}</Card.Title>
		<Card.Description>{$t("admin.login.check_email_body")}</Card.Description>
	</Card.Header>
	<Card.Content>
		<p class="text-sm text-muted-foreground">{$t(flash.success)}</p>
	</Card.Content>
{:else}
	<Card.Header>
		<Card.Title>{$t("admin.login.title")}</Card.Title>
		<Card.Description>{$t("admin.login.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if flash.error}
			<p class="mb-4 text-sm text-destructive">{$t(flash.error)}</p>
		{/if}
		<form {onsubmit}>
			<div class="grid gap-2">
				<Label for="email">{$t("admin.login.email")}</Label>
				<Input id="email" type="email" name="email" bind:value={email} required autocomplete="email" />
				{#if errors.email}
					<p class="text-sm text-destructive">{errors.email}</p>
				{/if}
			</div>
			<Button type="submit" class="mt-4 w-full">{$t("admin.login.submit")}</Button>
		</form>
	</Card.Content>
{/if}
