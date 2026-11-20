<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Badge } from "@/components/ui/badge";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Card from "@/components/ui/card";
	import * as Table from "@/components/ui/table";
	import * as Dialog from "@/components/ui/dialog";
	import CheckIcon from "@lucide/svelte/icons/check";
	import XIcon from "@lucide/svelte/icons/x";

	let { user, memberships, activity, errors = {} } = $props();

	// svelte-ignore state_referenced_locally
	let name = $state(user.name);
	// svelte-ignore state_referenced_locally
	let email = $state(user.email);
	// svelte-ignore state_referenced_locally
	let locale = $state(user.locale);

	const flags = ["manage_projects", "manage_members", "manage_settings"];

	function save(event) {
		event.preventDefault();
		router.patch(`/admin/users/${user.id}`, { name, email, locale });
	}

	function suspend() {
		router.post(`/admin/users/${user.id}/suspend`);
	}

	function unsuspend() {
		router.post(`/admin/users/${user.id}/unsuspend`);
	}

	function impersonate() {
		router.post(`/admin/users/${user.id}/impersonate`);
	}

	function destroy() {
		router.delete(`/admin/users/${user.id}`);
	}
</script>

<div class="flex items-center gap-3">
	<div class="flex-1">
		<h1 class="text-2xl font-semibold">{user.name || user.email}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{user.email}</p>
	</div>
	{#if user.suspended}
		<Badge variant="destructive">{$t("admin.users.status_suspended")}</Badge>
	{:else}
		<Badge variant="secondary">{$t("admin.users.status_active")}</Badge>
	{/if}
</div>

<div class="mt-6 grid gap-6 lg:grid-cols-2">
	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("admin.users.profile_title")}</Card.Title>
			<Card.Description>{$t("admin.users.profile_subtitle")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<form onsubmit={save} class="grid gap-4">
				<div class="grid gap-2">
					<Label for="name">{$t("admin.users.field_name")}</Label>
					<Input id="name" name="name" bind:value={name} required />
					{#if errors.name}
						<p class="text-sm text-destructive">{errors.name}</p>
					{/if}
				</div>
				<div class="grid gap-2">
					<Label for="email">{$t("admin.users.field_email")}</Label>
					<Input id="email" type="email" name="email" bind:value={email} required />
					{#if errors.email}
						<p class="text-sm text-destructive">{errors.email}</p>
					{/if}
				</div>
				<div class="grid gap-2">
					<Label for="locale">{$t("settings.profile.locale")}</Label>
					<select
						id="locale"
						name="locale"
						bind:value={locale}
						class="border-input bg-background flex h-9 w-full rounded-md border px-3 py-1 text-sm"
					>
						<option value="en">{$t("app.locale.en")}</option>
						<option value="id">{$t("app.locale.id")}</option>
					</select>
				</div>
				<div class="text-sm text-muted-foreground">
					{#if user.emailVerifiedAt}
						{$t("admin.users.verified_at", { values: { date: user.emailVerifiedAt } })}
					{:else}
						{$t("admin.users.unverified")}
					{/if}
				</div>
				<Button type="submit">{$t("admin.users.save")}</Button>
			</form>
			<form method="post" action={`/admin/users/${user.id}/export`} class="mt-4">
				<Button type="submit" variant="outline" class="w-full">{$t("admin.users.export_data")}</Button>
			</form>
		</Card.Content>
	</Card.Root>

	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("admin.users.danger_title")}</Card.Title>
			<Card.Description>{$t("admin.users.danger_subtitle")}</Card.Description>
		</Card.Header>
		<Card.Content class="space-y-6">
			<div>
				<h3 class="text-sm font-medium">{$t("admin.users.impersonate_action")}</h3>
				<p class="mt-1 text-sm text-muted-foreground">{$t("admin.users.impersonate_body")}</p>
				{#if user.suspended}
					<p class="mt-3 text-sm text-muted-foreground">{$t("admin.users.impersonate_suspended")}</p>
				{:else}
					<Dialog.Root>
						<Dialog.Trigger>
							{#snippet child({ props })}
								<Button variant="outline" class="mt-3" {...props}>
									{$t("admin.users.impersonate_action")}
								</Button>
							{/snippet}
						</Dialog.Trigger>
						<Dialog.Content>
							<Dialog.Header>
								<Dialog.Title>{$t("admin.users.impersonate_action")}</Dialog.Title>
								<Dialog.Description>{$t("admin.users.impersonate_confirm")}</Dialog.Description>
							</Dialog.Header>
							<Dialog.Footer>
								<Dialog.Close>
									{#snippet child({ props })}
										<Button variant="outline" {...props}>{$t("admin.users.cancel")}</Button>
									{/snippet}
								</Dialog.Close>
								<Button onclick={impersonate}>{$t("admin.users.impersonate_action")}</Button>
							</Dialog.Footer>
						</Dialog.Content>
					</Dialog.Root>
				{/if}
			</div>

			<div>
				<h3 class="text-sm font-medium">{$t("admin.users.suspend_title")}</h3>
				<p class="mt-1 text-sm text-muted-foreground">{$t("admin.users.suspend_body")}</p>
				{#if user.suspended}
					<Button variant="outline" class="mt-3" onclick={unsuspend}>
						{$t("admin.users.unsuspend_action")}
					</Button>
				{:else}
					<Dialog.Root>
						<Dialog.Trigger>
							{#snippet child({ props })}
								<Button variant="destructive" class="mt-3" {...props}>
									{$t("admin.users.suspend_action")}
								</Button>
							{/snippet}
						</Dialog.Trigger>
						<Dialog.Content>
							<Dialog.Header>
								<Dialog.Title>{$t("admin.users.suspend_title")}</Dialog.Title>
								<Dialog.Description>{$t("admin.users.suspend_confirm")}</Dialog.Description>
							</Dialog.Header>
							<Dialog.Footer>
								<Dialog.Close>
									{#snippet child({ props })}
										<Button variant="outline" {...props}>{$t("admin.users.cancel")}</Button>
									{/snippet}
								</Dialog.Close>
								<Button variant="destructive" onclick={suspend}>
									{$t("admin.users.suspend_action")}
								</Button>
							</Dialog.Footer>
						</Dialog.Content>
					</Dialog.Root>
				{/if}
			</div>

			<hr class="border-t" />

			<div>
				<h3 class="text-sm font-medium">{$t("admin.users.delete_title")}</h3>
				<p class="mt-1 text-sm text-muted-foreground">{$t("admin.users.delete_body")}</p>
				<Dialog.Root>
					<Dialog.Trigger>
						{#snippet child({ props })}
							<Button variant="destructive" class="mt-3" {...props}>
								{$t("admin.users.delete_action")}
							</Button>
						{/snippet}
					</Dialog.Trigger>
					<Dialog.Content>
						<Dialog.Header>
							<Dialog.Title>{$t("admin.users.delete_title")}</Dialog.Title>
							<Dialog.Description>{$t("admin.users.delete_confirm")}</Dialog.Description>
						</Dialog.Header>
						<Dialog.Footer>
							<Dialog.Close>
								{#snippet child({ props })}
									<Button variant="outline" {...props}>{$t("admin.users.cancel")}</Button>
								{/snippet}
							</Dialog.Close>
							<Button variant="destructive" onclick={destroy}>
								{$t("admin.users.delete_action")}
							</Button>
						</Dialog.Footer>
					</Dialog.Content>
				</Dialog.Root>
			</div>
		</Card.Content>
	</Card.Root>
</div>

<Card.Root class="mt-6">
	<Card.Header>
		<Card.Title>{$t("admin.users.memberships_title")}</Card.Title>
	</Card.Header>
	<Card.Content>
		{#if memberships.length === 0}
			<p class="text-sm text-muted-foreground">{$t("admin.users.memberships_empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>{$t("admin.users.memberships_team")}</Table.Head>
						{#each flags as flag (flag)}
							<Table.Head class="text-center">{$t(`team.members.flags.${flag}`)}</Table.Head>
						{/each}
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each memberships as membership (membership.teamId)}
						<Table.Row>
							<Table.Cell>
								{membership.teamName}
								{#if membership.isOwner}
									<span class="ml-1 text-xs text-muted-foreground">
										({$t("team.members.owner")})
									</span>
								{/if}
							</Table.Cell>
							{#each flags as flag (flag)}
								<Table.Cell class="text-center">
									{#if membership.isOwner || membership.permissions[flag]}
										<CheckIcon class="mx-auto size-4 text-primary" />
									{:else}
										<XIcon class="mx-auto size-4 text-muted-foreground" />
									{/if}
								</Table.Cell>
							{/each}
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Card.Content>
</Card.Root>

<Card.Root class="mt-6">
	<Card.Header>
		<Card.Title>{$t("admin.users.activity_title")}</Card.Title>
	</Card.Header>
	<Card.Content>
		{#if activity.length === 0}
			<p class="text-sm text-muted-foreground">{$t("admin.users.activity_empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>{$t("admin.users.activity_time")}</Table.Head>
						<Table.Head>{$t("admin.users.activity_action")}</Table.Head>
						<Table.Head>{$t("admin.users.activity_actor")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each activity as row (row.id)}
						<Table.Row>
							<Table.Cell class="text-muted-foreground">{row.createdAt}</Table.Cell>
							<Table.Cell>{row.action}</Table.Cell>
							<Table.Cell>
								<Badge variant={row.actorType === "admin" ? "secondary" : "outline"}>
									{row.actorType}
								</Badge>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Card.Content>
</Card.Root>
