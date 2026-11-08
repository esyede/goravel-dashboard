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

	let { admins = [], self, errors = {} } = $props();

	let createOpen = $state(false);
	let createName = $state("");
	let createEmail = $state("");

	let editTarget = $state(null);
	let editName = $state("");
	let editEmail = $state("");
	let editActive = $state(true);

	let deactivateTarget = $state(null);

	function openEdit(admin) {
		editTarget = admin;
		editName = admin.name;
		editEmail = admin.email;
		editActive = !admin.suspended;
	}

	function create(event) {
		event.preventDefault();
		router.post("/admin/admins", { name: createName, email: createEmail }, {
			onSuccess: () => {
				createOpen = false;
				createName = "";
				createEmail = "";
			},
		});
	}

	function saveEdit(event) {
		event.preventDefault();
		router.patch(`/admin/admins/${editTarget.id}`, {
			name: editName,
			email: editEmail,
			active: String(editActive),
		}, {
			onSuccess: () => (editTarget = null),
		});
	}

	function deactivate() {
		router.post(`/admin/admins/${deactivateTarget.id}/deactivate`, {}, {
			onSuccess: () => (deactivateTarget = null),
		});
	}
</script>

<div class="flex items-start justify-between gap-4">
	<div>
		<h1 class="text-2xl font-semibold">{$t("admin.admins.title")}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{$t("admin.admins.subtitle")}</p>
	</div>
	<Dialog.Root bind:open={createOpen}>
		<Dialog.Trigger>
			{#snippet child({ props })}
				<Button {...props}>{$t("admin.admins.create")}</Button>
			{/snippet}
		</Dialog.Trigger>
		<Dialog.Content>
			<Dialog.Header>
				<Dialog.Title>{$t("admin.admins.create_title")}</Dialog.Title>
			</Dialog.Header>
			<form onsubmit={create} class="grid gap-4">
				<div class="grid gap-2">
					<Label for="create-name">{$t("admin.admins.field_name")}</Label>
					<Input id="create-name" bind:value={createName} required />
				</div>
				<div class="grid gap-2">
					<Label for="create-email">{$t("admin.admins.field_email")}</Label>
					<Input id="create-email" type="email" bind:value={createEmail} required />
				</div>
				{#if errors.name}
					<p class="text-sm text-destructive">{errors.name}</p>
				{/if}
				{#if errors.email}
					<p class="text-sm text-destructive">{errors.email}</p>
				{/if}
				<Dialog.Footer>
					<Button type="submit">{$t("admin.admins.create")}</Button>
				</Dialog.Footer>
			</form>
		</Dialog.Content>
	</Dialog.Root>
</div>

<Card.Root class="mt-6">
	<Card.Content>
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>{$t("admin.admins.column_admin")}</Table.Head>
					<Table.Head>{$t("admin.admins.column_status")}</Table.Head>
					<Table.Head>{$t("admin.admins.column_last_login")}</Table.Head>
					<Table.Head class="text-right">{$t("admin.admins.column_actions")}</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each admins as admin (admin.id)}
					<Table.Row>
						<Table.Cell>
							<div class="font-medium">
								{admin.name || admin.email}
								{#if admin.id === self}
									<span class="ml-1 text-xs text-muted-foreground">({$t("admin.admins.you")})</span>
								{/if}
							</div>
							<div class="text-xs text-muted-foreground">{admin.email}</div>
						</Table.Cell>
						<Table.Cell>
							{#if admin.suspended}
								<Badge variant="destructive">{$t("admin.admins.status_inactive")}</Badge>
							{:else}
								<Badge variant="secondary">{$t("admin.admins.status_active")}</Badge>
							{/if}
						</Table.Cell>
						<Table.Cell class="text-muted-foreground">{admin.lastLoginAt || $t("admin.admins.never")}</Table.Cell>
						<Table.Cell class="text-right">
							<div class="flex items-center justify-end gap-2">
								<Button variant="outline" size="sm" onclick={() => openEdit(admin)}>
									{$t("admin.admins.edit")}
								</Button>
								{#if !admin.suspended && admin.id !== self}
									<Button variant="destructive" size="sm" onclick={() => (deactivateTarget = admin)}>
										{$t("admin.admins.deactivate")}
									</Button>
								{/if}
							</div>
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	</Card.Content>
</Card.Root>

<Dialog.Root open={editTarget !== null} onOpenChange={(open) => !open && (editTarget = null)}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("admin.admins.edit_title")}</Dialog.Title>
		</Dialog.Header>
		<form onsubmit={saveEdit} class="grid gap-4">
			<div class="grid gap-2">
				<Label for="edit-name">{$t("admin.admins.field_name")}</Label>
				<Input id="edit-name" bind:value={editName} required />
			</div>
			<div class="grid gap-2">
				<Label for="edit-email">{$t("admin.admins.field_email")}</Label>
				<Input id="edit-email" type="email" bind:value={editEmail} required />
			</div>
			<label class="flex items-center gap-2 text-sm">
				<input type="checkbox" bind:checked={editActive} />
				{$t("admin.admins.field_active")}
			</label>
			{#if errors.name}
				<p class="text-sm text-destructive">{errors.name}</p>
			{/if}
			{#if errors.email}
				<p class="text-sm text-destructive">{errors.email}</p>
			{/if}
			<Dialog.Footer>
				<Button type="button" variant="outline" onclick={() => (editTarget = null)}>
					{$t("admin.admins.cancel")}
				</Button>
				<Button type="submit">{$t("admin.admins.save")}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root open={deactivateTarget !== null} onOpenChange={(open) => !open && (deactivateTarget = null)}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("admin.admins.deactivate_title")}</Dialog.Title>
			<Dialog.Description>
				{$t("admin.admins.deactivate_confirm", { values: { admin: deactivateTarget?.name || deactivateTarget?.email } })}
			</Dialog.Description>
		</Dialog.Header>
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (deactivateTarget = null)}>{$t("admin.admins.cancel")}</Button>
			<Button variant="destructive" onclick={deactivate}>{$t("admin.admins.deactivate")}</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
