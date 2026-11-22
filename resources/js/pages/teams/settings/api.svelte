<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import Panel from "@/components/app/panel.svelte";
	import * as Dialog from "@/components/ui/dialog";
	import * as Table from "@/components/ui/table";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
	import TeamSettingsNav from "@/components/app/team-settings-nav.svelte";
	import PlusIcon from "@lucide/svelte/icons/plus";
	import CopyIcon from "@lucide/svelte/icons/copy";

	let { currentTeam, tokens = [], flash = {}, errors = {} } = $props();

	const base = $derived(`/teams/${currentTeam.id}/settings/api`);

	let name = $state("");
	let expiresAt = $state("");
	let createOpen = $state(false);
	let revoking = $state(null);
	let processing = $state(false);
	let rawCopied = $state(false);

	const rawToken = $derived(flash.apiToken || null);

	function create(event) {
		event.preventDefault();
		router.post(
			base,
			{ name, expires_at: expiresAt },
			{
				onStart: () => (processing = true),
				onFinish: () => (processing = false),
				onSuccess: () => {
					name = "";
					expiresAt = "";
					rawCopied = false;
					createOpen = false;
				},
			},
		);
	}

	function revoke() {
		router.delete(`${base}/${revoking.id}`, {
			preserveScroll: true,
			onStart: () => (processing = true),
			onFinish: () => {
				processing = false;
				revoking = null;
			},
		});
	}

	async function copyRaw() {
		await navigator.clipboard.writeText(rawToken);
		rawCopied = true;
	}
</script>

<PageHeader
	title={$t("team.settings.api.title")}
	description={$t("team.settings.api.subtitle")}
	breadcrumbs={[{ label: currentTeam.name, href: `/teams/${currentTeam.id}/dashboard` }, { label: $t("team.settings.api.title") }]}
>
	{#snippet actions()}
		<Button onclick={() => (createOpen = true)}>
			<PlusIcon />
			{$t("team.settings.api.create")}
		</Button>
	{/snippet}
</PageHeader>

<TeamSettingsNav team={currentTeam} active="api" />

<div class="grid gap-6">
	{#if rawToken}
		<Panel title={$t("team.settings.api.raw_title")} description={$t("team.settings.api.raw_warning")} class="border-amber-500/50">
			<div class="flex flex-col gap-2 sm:flex-row sm:items-center">
				<code class="flex-1 overflow-x-auto rounded-md border bg-muted px-3 py-2 font-mono text-sm">{rawToken}</code>
				<Button variant="outline" onclick={copyRaw}>
					<CopyIcon />
					{rawCopied ? $t("team.settings.api.raw_copied") : $t("team.settings.api.raw_copy")}
				</Button>
			</div>
		</Panel>
	{/if}

	<Panel flush>
			{#if tokens.length === 0}
				<p class="px-4 py-10 text-sm text-muted-foreground">{$t("team.settings.api.empty")}</p>
			{:else}
				<Table.Root>
					<Table.Header>
						<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
							<Table.Head>{$t("team.settings.api.name")}</Table.Head>
							<Table.Head>{$t("team.settings.api.created")}</Table.Head>
							<Table.Head>{$t("team.settings.api.last_used")}</Table.Head>
							<Table.Head>{$t("team.settings.api.expires")}</Table.Head>
							<Table.Head>{$t("team.settings.api.status")}</Table.Head>
							<Table.Head></Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each tokens as token (token.id)}
							<Table.Row>
								<Table.Cell class="font-medium">{token.name}</Table.Cell>
								<Table.Cell class="text-muted-foreground">{token.created_at ?? $t("team.settings.api.none")}</Table.Cell>
								<Table.Cell class="text-muted-foreground">{token.last_used_at ?? $t("team.settings.api.never")}</Table.Cell>
								<Table.Cell class="text-muted-foreground">{token.expires_at ?? $t("team.settings.api.never")}</Table.Cell>
								<Table.Cell>
									{#if token.revoked_at}
										<Badge variant="destructive">{$t("team.settings.api.status_revoked")}</Badge>
									{:else}
										<Badge variant="secondary">{$t("team.settings.api.status_active")}</Badge>
									{/if}
								</Table.Cell>
								<Table.Cell class="text-right">
									{#if !token.revoked_at}
										<Button variant="outline" size="sm" onclick={() => (revoking = token)}>
											{$t("team.settings.api.revoke")}
										</Button>
									{/if}
								</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			{/if}
	</Panel>
</div>

<Dialog.Root bind:open={createOpen}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("team.settings.api.create_title")}</Dialog.Title>
			<Dialog.Description>{$t("team.settings.api.create_desc")}</Dialog.Description>
		</Dialog.Header>
		<form onsubmit={create} class="grid gap-4">
			<div class="grid gap-2">
				<Label for="token-name">{$t("team.settings.api.name_label")}</Label>
				<Input
					id="token-name"
					bind:value={name}
					placeholder={$t("team.settings.api.name_placeholder")}
					required
					aria-invalid={Boolean(errors.name)}
				/>
				{#if errors.name}
					<p class="text-sm text-destructive">{errors.name}</p>
				{/if}
			</div>
			<div class="grid gap-2">
				<Label for="token-expires">{$t("team.settings.api.expires_label")}</Label>
				<Input id="token-expires" type="date" bind:value={expiresAt} aria-invalid={Boolean(errors.expires_at)} />
				<p class="text-xs text-muted-foreground">{$t("team.settings.api.expires_hint")}</p>
				{#if errors.expires_at}
					<p class="text-sm text-destructive">{errors.expires_at}</p>
				{/if}
			</div>
			<Dialog.Footer>
				<Button type="submit" disabled={processing}>{$t("team.settings.api.submit")}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root open={revoking !== null} onOpenChange={(open) => !open && (revoking = null)}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("team.settings.api.revoke_title")}</Dialog.Title>
			<Dialog.Description>{$t("team.settings.api.revoke_desc")}</Dialog.Description>
		</Dialog.Header>
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (revoking = null)}>{$t("team.settings.api.cancel")}</Button>
			<Button variant="destructive" disabled={processing} onclick={revoke}>
				{$t("team.settings.api.revoke_action")}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
