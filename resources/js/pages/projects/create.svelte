<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Textarea } from "@/components/ui/textarea";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";

	let { currentTeam, errors = {} } = $props();

	let name = $state("");
	let description = $state("");

	function onsubmit(event) {
		event.preventDefault();
		router.post(`/teams/${currentTeam.id}/projects/create`, { name, description });
	}
</script>

<nav class="mb-4 flex items-center gap-1 text-sm text-muted-foreground">
	<a href={`/teams/${currentTeam.id}/dashboard`} class="hover:underline">{currentTeam.name}</a>
	<ChevronRightIcon class="size-4" />
	<a href={`/teams/${currentTeam.id}/projects`} class="hover:underline">{$t("project.title")}</a>
	<ChevronRightIcon class="size-4" />
	<span class="text-foreground">{$t("project.create.title")}</span>
</nav>

<Card.Root class="mx-auto max-w-md">
	<Card.Header>
		<Card.Title>{$t("project.create.title")}</Card.Title>
		<Card.Description>{$t("project.create.subtitle")}</Card.Description>
	</Card.Header>
	<Card.Content>
		<form {onsubmit}>
			<div class="grid gap-2">
				<Label for="name">{$t("project.name")}</Label>
				<Input id="name" name="name" bind:value={name} maxlength={120} required />
				{#if errors.name}
					<p class="text-sm text-destructive">{errors.name}</p>
				{/if}
			</div>
			<div class="mt-4 grid gap-2">
				<Label for="description">{$t("project.description")}</Label>
				<Textarea id="description" name="description" bind:value={description} maxlength={2000} />
				{#if errors.description}
					<p class="text-sm text-destructive">{errors.description}</p>
				{/if}
			</div>
			<Button type="submit" class="mt-4 w-full">{$t("project.create.submit")}</Button>
		</form>
	</Card.Content>
</Card.Root>
