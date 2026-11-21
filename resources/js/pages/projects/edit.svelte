<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Textarea } from "@/components/ui/textarea";
	import PageHeader from "@/components/app/page-header.svelte";

	let { currentTeam, project, errors = {} } = $props();

	const base = $derived(`/teams/${currentTeam.id}`);
	const canWrite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_projects);

	// svelte-ignore state_referenced_locally
	let name = $state(project.name);
	// svelte-ignore state_referenced_locally
	let description = $state(project.description);
	let processing = $state(false);

	const track = { onStart: () => (processing = true), onFinish: () => (processing = false) };

	function onsubmit(event) {
		event.preventDefault();
		router.patch(`${base}/projects/${project.id}`, { name, description }, track);
	}

	function destroy() {
		router.delete(`${base}/projects/${project.id}`, track);
	}
</script>

<PageHeader
	title={$t("project.edit.title")}
	description={$t("project.edit.subtitle")}
	breadcrumbs={[
		{ label: currentTeam.name, href: `${base}/dashboard` },
		{ label: $t("project.title"), href: `${base}/projects` },
		{ label: project.name, href: `${base}/projects/${project.id}` },
		{ label: $t("project.edit.title") },
	]}
/>

<div class="grid max-w-2xl gap-6">
	<Card.Root>
		<Card.Content>
			<form {onsubmit} class="grid gap-5">
				<div class="grid gap-2">
					<Label for="name">{$t("project.name")}</Label>
					<Input
						id="name"
						name="name"
						bind:value={name}
						maxlength={120}
						required
						disabled={!canWrite}
						aria-invalid={Boolean(errors.name)}
					/>
					{#if errors.name}
						<p class="text-sm text-destructive">{errors.name}</p>
					{/if}
				</div>
				<div class="grid gap-2">
					<Label for="description">{$t("project.description")}</Label>
					<Textarea
						id="description"
						name="description"
						rows={5}
						bind:value={description}
						maxlength={2000}
						disabled={!canWrite}
						aria-invalid={Boolean(errors.description)}
					/>
					{#if errors.description}
						<p class="text-sm text-destructive">{errors.description}</p>
					{/if}
				</div>
				{#if canWrite}
					<div class="flex justify-end gap-2">
						<Button variant="outline" href={`${base}/projects/${project.id}`}>{$t("project.delete.cancel")}</Button>
						<Button type="submit" disabled={processing}>{$t("project.edit.submit")}</Button>
					</div>
				{/if}
			</form>
		</Card.Content>
	</Card.Root>

	{#if canWrite}
		<Card.Root class="border-destructive/30">
			<Card.Header>
				<Card.Title>{$t("project.delete.title")}</Card.Title>
				<Card.Description>{$t("project.delete.body")}</Card.Description>
			</Card.Header>
			<Card.Content>
				<Dialog.Root>
					<Dialog.Trigger>
						{#snippet child({ props })}
							<Button variant="destructive" class="self-start" {...props}>{$t("project.delete.title")}</Button>
						{/snippet}
					</Dialog.Trigger>
					<Dialog.Content>
						<Dialog.Header>
							<Dialog.Title>{$t("project.delete.title")}</Dialog.Title>
							<Dialog.Description>{$t("project.delete.body")}</Dialog.Description>
						</Dialog.Header>
						<Dialog.Footer>
							<Dialog.Close>
								{#snippet child({ props })}
									<Button variant="outline" {...props}>{$t("project.delete.cancel")}</Button>
								{/snippet}
							</Dialog.Close>
							<Button variant="destructive" disabled={processing} onclick={destroy}>
								{$t("project.delete.confirm")}
							</Button>
						</Dialog.Footer>
					</Dialog.Content>
				</Dialog.Root>
			</Card.Content>
		</Card.Root>
	{/if}
</div>
