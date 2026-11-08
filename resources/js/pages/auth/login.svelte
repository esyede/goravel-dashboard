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
		router.post("/login/magic-link", { email });
	}
</script>

{#if flash.success}
	<Card.Header>
		<Card.Title>{$t("auth.login.check_email_title")}</Card.Title>
		<Card.Description>{$t("auth.login.check_email_body")}</Card.Description>
	</Card.Header>
	<Card.Content>
		<p class="text-sm text-muted-foreground">{$t(flash.success)}</p>
	</Card.Content>
{:else}
	<Card.Header>
		<Card.Title>{$t("auth.login.title")}</Card.Title>
		<Card.Description>{$t("auth.login.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if flash.error}
			<p class="mb-4 text-sm text-destructive">{$t(flash.error)}</p>
		{/if}
		<form {onsubmit}>
			<div class="grid gap-2">
				<Label for="email">{$t("auth.login.email")}</Label>
				<Input id="email" type="email" name="email" bind:value={email} required autocomplete="email" />
				{#if errors.email}
					<p class="text-sm text-destructive">{errors.email}</p>
				{/if}
			</div>
			<Button type="submit" class="mt-4 w-full">{$t("auth.login.submit")}</Button>
		</form>
	</Card.Content>
{/if}
