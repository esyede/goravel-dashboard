<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import UsersIcon from "@lucide/svelte/icons/users";

	let { errors = {} } = $props();

	let name = $state("");
	let processing = $state(false);

	function onsubmit(event) {
		event.preventDefault();
		router.post("/teams", { name }, { onStart: () => (processing = true), onFinish: () => (processing = false) });
	}
</script>

<div class="flex justify-center py-6 sm:py-12">
	<Card.Root class="w-full max-w-md">
		<Card.Header class="items-center text-center">
			<div class="mx-auto mb-2 flex size-12 items-center justify-center rounded-full bg-primary/10 text-primary">
				<UsersIcon class="size-6" />
			</div>
			<Card.Title class="text-xl">{$t("team.create.title")}</Card.Title>
			<Card.Description>{$t("team.create.subtitle")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<form {onsubmit} class="grid gap-4">
				<div class="grid gap-2">
					<Label for="name">{$t("team.create.name")}</Label>
					<Input id="name" name="name" bind:value={name} required aria-invalid={Boolean(errors.name)} />
					{#if errors.name}
						<p class="text-sm text-destructive">{errors.name}</p>
					{/if}
				</div>
				<Button type="submit" class="w-full" disabled={processing}>{$t("team.create.submit")}</Button>
			</form>
		</Card.Content>
	</Card.Root>
</div>
