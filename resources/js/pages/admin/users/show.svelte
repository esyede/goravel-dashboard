<script>
	import Frame from "@/components/app/frame.svelte";
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Badge } from "@/components/ui/badge";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import Panel from "@/components/app/panel.svelte";
	import * as Table from "@/components/ui/table";
	import * as Dialog from "@/components/ui/dialog";
	import * as Avatar from "@/components/ui/avatar";
	import * as Select from "@/components/ui/select";
	import { activityLabel } from "@/lib/activity";
	import CheckIcon from "@lucide/svelte/icons/check";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
	import XIcon from "@lucide/svelte/icons/x";

	let { user, memberships, activity, errors = {} } = $props();

	// svelte-ignore state_referenced_locally
	let name = $state(user.name);
	// svelte-ignore state_referenced_locally
	let email = $state(user.email);
	// svelte-ignore state_referenced_locally
	let locale = $state(user.locale);

	const flags = ["manage_projects", "manage_members", "manage_settings"];
	const initials = $derived(
		(user.name || user.email)
			.split(/[\s@.]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((part) => part[0].toUpperCase())
			.join(""),
	);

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

<nav class="mb-2 flex items-center gap-1 text-sm text-muted-foreground" aria-label="Breadcrumb">
	<a href="/admin/users" class="hover:text-foreground">{$t("admin.users.title")}</a>
	<ChevronRightIcon class="size-3.5" />
	<span class="truncate text-foreground">{user.name || user.email}</span>
</nav>

<div class="flex flex-wrap items-center gap-4">
	<Avatar.Root class="size-12">
		<Avatar.Fallback class="text-base font-semibold">{initials}</Avatar.Fallback>
	</Avatar.Root>
	<div class="min-w-0 flex-1">
		<h1 class="truncate text-xl font-semibold">{user.name || user.email}</h1>
		<p class="truncate text-sm text-muted-foreground">{user.email}</p>
	</div>
	<div class="flex items-center gap-2">
		{#if user.suspended}
			<Badge variant="destructive">{$t("admin.users.status_suspended")}</Badge>
		{:else}
			<Badge variant="secondary" class="gap-1.5">
				<span class="size-1.5 rounded-full bg-emerald-500"></span>
				{$t("admin.users.status_active")}
			</Badge>
		{/if}
		<form method="post" action={`/admin/users/${user.id}/export`}>
			<Button type="submit" variant="outline" size="sm">
				<DownloadIcon />
				{$t("admin.users.export_data")}
			</Button>
		</form>
	</div>
</div>

<div class="grid gap-4">
	<Frame title={$t("admin.users.profile_title")} description={$t("admin.users.profile_subtitle")}>
			<form onsubmit={save} class="grid max-w-xl gap-4">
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
					<Select.Root type="single" bind:value={locale}>
						<Select.Trigger id="locale" class="w-full">
							{$t(locale === "id" ? "app.locale.id" : "app.locale.en")}
						</Select.Trigger>
						<Select.Content>
							<Select.Item value="en">{$t("app.locale.en")}</Select.Item>
							<Select.Item value="id">{$t("app.locale.id")}</Select.Item>
						</Select.Content>
					</Select.Root>
				</div>
				<div class="text-sm text-muted-foreground">
					{#if user.emailVerifiedAt}
						{$t("admin.users.verified_at", { values: { date: user.emailVerifiedAt } })}
					{:else}
						{$t("admin.users.unverified")}
					{/if}
				</div>
				<div>
					<Button type="submit">{$t("admin.users.save")}</Button>
				</div>
			</form>
	</Frame>

	<Frame title={$t("admin.users.danger_title")} description={$t("admin.users.danger_subtitle")} tone="danger">
		<div class="space-y-6">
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
		</div>
	</Frame>
</div>

<Panel title={$t("admin.users.memberships_title")} flush>
		{#if memberships.length === 0}
			<p class="px-4 py-6 text-sm text-muted-foreground">{$t("admin.users.memberships_empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
						<Table.Head>{$t("admin.users.memberships_team")}</Table.Head>
						<Table.Head>{$t("team.members.role")}</Table.Head>
						{#each flags as flag (flag)}
							<Table.Head class="text-center">{$t(`team.members.flags.${flag}`)}</Table.Head>
						{/each}
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each memberships as membership (membership.teamId)}
						<Table.Row>
							<Table.Cell class="font-medium">{membership.teamName}</Table.Cell>
							<Table.Cell>
								<Badge variant={membership.isOwner ? "secondary" : "outline"}>
									{$t(`team.roles.${membership.isOwner ? "owner" : membership.role}`)}
								</Badge>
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
</Panel>

<Panel title={$t("admin.users.activity_title")} flush>
		{#if activity.length === 0}
			<p class="px-4 py-6 text-sm text-muted-foreground">{$t("admin.users.activity_empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent [&_th]:h-9 [&_th]:text-xs [&_th]:font-medium [&_th]:text-muted-foreground">
						<Table.Head>{$t("admin.users.activity_time")}</Table.Head>
						<Table.Head>{$t("admin.users.activity_action")}</Table.Head>
						<Table.Head>{$t("admin.users.activity_actor")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each activity as row (row.id)}
						<Table.Row>
							<Table.Cell class="text-muted-foreground">{row.createdAt}</Table.Cell>
							<Table.Cell>
								<p class="first-letter:uppercase">{activityLabel($t, row.action)}</p>
								<code class="text-[11px] text-muted-foreground">{row.action}</code>
							</Table.Cell>
							<Table.Cell>
								<span class="text-xs text-muted-foreground">{$t(`admin.activity.actor_${row.actorType}`)}</span>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
</Panel>
