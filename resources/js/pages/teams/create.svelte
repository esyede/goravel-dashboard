<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";

	let { errors = {} } = $props();

	let name = $state("");

	function onsubmit(event) {
		event.preventDefault();
		router.post("/teams", { name });
	}
</script>

<Card.Root class="mx-auto max-w-md">
	<Card.Header>
		<Card.Title>{$t("team.create.title")}</Card.Title>
		<Card.Description>{$t("team.create.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
		<form {onsubmit}>
			<div class="grid gap-2">
				<Label for="name">{$t("team.create.name")}</Label>
				<Input id="name" name="name" bind:value={name} required />
				{#if errors.name}
					<p class="text-sm text-destructive">{errors.name}</p>
				{/if}
			</div>
			<Button type="submit" class="mt-4 w-full">{$t("team.create.submit")}</Button>
		</form>
	</Card.Content>
</Card.Root>
