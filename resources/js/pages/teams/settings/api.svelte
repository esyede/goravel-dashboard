<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";

	let { currentTeam, tokens = [], flash = {}, errors = {} } = $props();

	let name = $state("");
	let expiresAt = $state("");
	let rawCopied = $state(false);

	const rawToken = $derived(flash.apiToken || null);

	function create(event) {
		event.preventDefault();
		router.post(
			`/teams/${currentTeam.id}/settings/api`,
			{ name, expires_at: expiresAt },
			{ onSuccess: () => ((name = ""), (expiresAt = "")) },
		);
	}

	function revoke(id) {
		router.delete(`/teams/${currentTeam.id}/settings/api/${id}`);
	}

	async function copyRaw() {
		await navigator.clipboard.writeText(rawToken);
		rawCopied = true;
	}
</script>

<div>
	<h1 class="text-2xl font-semibold">{$t("team.settings.api.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("team.settings.api.subtitle")}</p>
</div>

{#if rawToken}
	<Card.Root class="mt-6 border-primary">
		<Card.Header>
			<Card.Title>{$t("team.settings.api.raw_title")}</Card.Title>
			<Card.Description>{$t("team.settings.api.raw_warning")}</Card.Description>
		</Card.Header>
		<Card.Content class="flex items-center gap-2">
			<code class="flex-1 overflow-x-auto rounded-md border bg-muted px-3 py-2 text-sm">{rawToken}</code>
			<Button variant="outline" onclick={copyRaw}>
				{rawCopied ? $t("team.settings.api.raw_copied") : $t("team.settings.api.raw_copy")}
			</Button>
		</Card.Content>
	</Card.Root>
{/if}

<Card.Root class="mt-6">
	<Card.Header>
		<Card.Title>{$t("team.settings.api.title")}</Card.Title>
		<Card.Description>
			<Dialog.Root>
				<Dialog.Trigger>
					{#snippet child({ props })}
						<Button {...props}>{$t("team.settings.api.create")}</Button>
					{/snippet}
				</Dialog.Trigger>
				<Dialog.Content>
					<Dialog.Header>
						<Dialog.Title>{$t("team.settings.api.create_title")}</Dialog.Title>
						<Dialog.Description>{$t("team.settings.api.create_desc")}</Dialog.Description>
					</Dialog.Header>
					<form onsubmit={create} class="grid gap-4">
						<div class="grid gap-2">
							<Label for="token-name">{$t("team.settings.api.name_label")}</Label>
							<Input id="token-name" bind:value={name} placeholder={$t("team.settings.api.name_placeholder")} required />
							{#if errors.name}
								<p class="text-sm text-destructive">{errors.name}</p>
							{/if}
						</div>
						<div class="grid gap-2">
							<Label for="token-expires">{$t("team.settings.api.expires_label")}</Label>
							<Input id="token-expires" type="date" bind:value={expiresAt} />
							<p class="text-xs text-muted-foreground">{$t("team.settings.api.expires_hint")}</p>
							{#if errors.expires_at}
								<p class="text-sm text-destructive">{errors.expires_at}</p>
							{/if}
						</div>
						<div>
							<Button type="submit">{$t("team.settings.api.submit")}</Button>
						</div>
					</form>
				</Dialog.Content>
			</Dialog.Root>
		</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if tokens.length === 0}
			<p class="text-sm text-muted-foreground">{$t("team.settings.api.empty")}</p>
		{:else}
			<div class="overflow-x-auto">
				<table class="w-full text-sm">
					<thead>
						<tr class="border-b text-left text-muted-foreground">
							<th class="py-2 pr-4">{$t("team.settings.api.name")}</th>
							<th class="py-2 pr-4">{$t("team.settings.api.created")}</th>
							<th class="py-2 pr-4">{$t("team.settings.api.last_used")}</th>
							<th class="py-2 pr-4">{$t("team.settings.api.expires")}</th>
							<th class="py-2 pr-4">{$t("team.settings.api.status")}</th>
							<th class="py-2"></th>
						</tr>
					</thead>
					<tbody>
						{#each tokens as token (token.id)}
							<tr class="border-b">
								<td class="py-2 pr-4 font-medium">{token.name}</td>
								<td class="py-2 pr-4">{token.created_at ?? $t("team.settings.api.none")}</td>
								<td class="py-2 pr-4">{token.last_used_at ?? $t("team.settings.api.never")}</td>
								<td class="py-2 pr-4">{token.expires_at ?? $t("team.settings.api.never")}</td>
								<td class="py-2 pr-4">
									{#if token.revoked_at}
										<Badge variant="destructive">{$t("team.settings.api.status_revoked")}</Badge>
									{:else}
										<Badge variant="secondary">{$t("team.settings.api.status_active")}</Badge>
									{/if}
								</td>
								<td class="py-2 text-right">
									{#if !token.revoked_at}
										<Dialog.Root>
											<Dialog.Trigger>
												{#snippet child({ props })}
													<Button variant="outline" size="sm" {...props}>
														{$t("team.settings.api.revoke")}
													</Button>
												{/snippet}
											</Dialog.Trigger>
											<Dialog.Content>
												<Dialog.Header>
													<Dialog.Title>{$t("team.settings.api.revoke_title")}</Dialog.Title>
													<Dialog.Description>{$t("team.settings.api.revoke_desc")}</Dialog.Description>
												</Dialog.Header>
												<Dialog.Footer>
													<Dialog.Close>
														{#snippet child({ props })}
															<Button variant="outline" {...props}>{$t("team.settings.api.cancel")}</Button>
														{/snippet}
													</Dialog.Close>
													<Button variant="destructive" onclick={() => revoke(token.id)}>
														{$t("team.settings.api.revoke_action")}
													</Button>
												</Dialog.Footer>
											</Dialog.Content>
										</Dialog.Root>
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</Card.Content>
</Card.Root>
