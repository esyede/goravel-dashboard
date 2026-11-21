<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as Avatar from "@/components/ui/avatar";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import PageHeader from "@/components/app/page-header.svelte";
	import UserPlusIcon from "@lucide/svelte/icons/user-plus";
	import MailIcon from "@lucide/svelte/icons/mail";
	import CopyIcon from "@lucide/svelte/icons/copy";

	let {
		currentTeam,
		auth,
		members,
		pending = [],
		slotsUsed = 0,
		inviteLimit = 5,
		roles = ["admin", "editor", "viewer"],
		flash = {},
		errors = {},
	} = $props();

	const base = $derived(`/teams/${currentTeam.id}`);
	const isOwner = $derived(currentTeam.isOwner);
	const isAdmin = $derived(currentTeam.role === "admin");
	const canInvite = $derived(isOwner || currentTeam.permissions.manage_members);
	const atCap = $derived(slotsUsed >= inviteLimit);
	// The owner hands out any role; admins only editor/viewer (server enforces the same).
	const invitableRoles = $derived(isOwner ? roles : roles.filter((role) => role !== "admin"));

	let inviteOpen = $state(false);
	let inviteEmail = $state("");
	let inviteRole = $state("editor");
	let processing = $state(false);
	let copied = $state(false);
	let linkOpen = $state(false);

	// One confirmation dialog for every destructive action on this page.
	let confirm = $state(null);

	const track = {
		preserveScroll: true,
		onStart: () => (processing = true),
		onFinish: () => {
			processing = false;
			confirm = null;
		},
	};

	// The share link is flashed once after an invite; show it whenever a new one arrives.
	let lastLink = $state(null);
	$effect(() => {
		if (flash.inviteLink && flash.inviteLink !== lastLink) {
			lastLink = flash.inviteLink;
			copied = false;
			linkOpen = true;
		}
	});

	// Owner removes anyone but themselves; admins remove editors and viewers.
	function canManage(role) {
		if (role === "owner") {
			return false;
		}

		return isOwner || (isAdmin && role !== "admin");
	}

	function initials(member) {
		return (member.name || member.email)
			.split(/[\s@.]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((part) => part[0].toUpperCase())
			.join("");
	}

	function setRole(member, role) {
		if (role === member.role) {
			return;
		}
		router.patch(`${base}/members/${member.id}`, { role }, { preserveScroll: true });
	}

	function askRemove(member) {
		const name = member.name || member.email;
		confirm = {
			title: $t("team.members.confirm_remove_title", { values: { name } }),
			body: $t("team.members.confirm_remove_body"),
			action: $t("team.members.remove"),
			run: () => router.delete(`${base}/members/${member.id}`, track),
		};
	}

	function askLeave() {
		confirm = {
			title: $t("team.members.confirm_leave_title"),
			body: $t("team.members.confirm_leave_body"),
			action: $t("team.members.leave"),
			run: () => router.delete(`${base}/members/${auth.user.id}`, track),
		};
	}

	function askRevoke(invitation) {
		confirm = {
			title: $t("team.members.confirm_revoke_title"),
			body: $t("team.members.confirm_revoke_body", { values: { name: invitation.email } }),
			action: $t("team.members.revoke"),
			run: () => router.delete(`${base}/invitations/${invitation.id}`, track),
		};
	}

	function sendInvite(event) {
		event.preventDefault();
		router.post(
			`${base}/invitations`,
			{ email: inviteEmail, role: inviteRole },
			{
				preserveScroll: true,
				onStart: () => (processing = true),
				onFinish: () => (processing = false),
				onSuccess: () => {
					inviteOpen = false;
					inviteEmail = "";
				},
			},
		);
	}

	function resend(invitation) {
		router.post(`${base}/invitations/${invitation.id}/resend`, {}, { preserveScroll: true });
	}

	function copyLink() {
		navigator.clipboard.writeText(flash.inviteLink ?? lastLink).then(() => {
			copied = true;
		});
	}
</script>

<PageHeader title={$t("team.members.title")} description={$t("team.members.subtitle")}>
	{#snippet actions()}
		{#if canInvite}
			<div class="flex items-center gap-3">
				<span class="text-sm text-muted-foreground tabular-nums">
					{$t("team.members.cap", { values: { used: slotsUsed, limit: inviteLimit } })}
				</span>
				<Button onclick={() => (inviteOpen = true)} disabled={atCap}>
					<UserPlusIcon />
					{$t("team.members.invite")}
				</Button>
			</div>
		{/if}
	{/snippet}
</PageHeader>

<div class="grid gap-6">
	<Card.Root class="py-0">
		<ul class="divide-y">
			{#each members as member (member.id)}
				<li class="flex flex-wrap items-center gap-3 px-6 py-4">
					<Avatar.Root class="size-9">
						<Avatar.Fallback class="bg-primary/10 text-xs font-medium text-primary">{initials(member)}</Avatar.Fallback>
					</Avatar.Root>
					<div class="min-w-0 flex-1">
						<p class="truncate font-medium">
							{member.name || member.email}
							{#if member.id === auth.user.id}
								<span class="font-normal text-muted-foreground">({$t("team.members.you")})</span>
							{/if}
						</p>
						<p class="truncate text-sm text-muted-foreground">{member.email}</p>
					</div>
					<div class="flex items-center gap-2">
						{#if isOwner && !member.isOwner}
							<Select.Root type="single" value={member.role} onValueChange={(value) => setRole(member, value)}>
								<Select.Trigger class="w-32" aria-label={$t("team.members.role")}>
									{$t(`team.roles.${member.role}`)}
								</Select.Trigger>
								<Select.Content>
									{#each roles as role (role)}
										<Select.Item value={role}>{$t(`team.roles.${role}`)}</Select.Item>
									{/each}
								</Select.Content>
							</Select.Root>
						{:else}
							<Badge variant={member.isOwner ? "default" : "secondary"}>
								{$t(`team.roles.${member.role}`)}
							</Badge>
						{/if}
						{#if member.id === auth.user.id && !member.isOwner}
							<Button variant="outline" size="sm" onclick={askLeave}>{$t("team.members.leave")}</Button>
						{:else if canManage(member.role)}
							<Button variant="destructive" size="sm" onclick={() => askRemove(member)}>
								{$t("team.members.remove")}
							</Button>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
	</Card.Root>

	{#if canInvite}
		<Card.Root>
			<Card.Header>
				<Card.Title>{$t("team.members.pending_title")}</Card.Title>
			</Card.Header>
			<Card.Content>
				{#if pending.length === 0}
					<p class="text-sm text-muted-foreground">{$t("team.members.pending_empty")}</p>
				{:else}
					<ul class="-my-3 divide-y">
						{#each pending as invitation (invitation.id)}
							<li class="flex flex-wrap items-center gap-3 py-3">
								<MailIcon class="size-4 shrink-0 text-muted-foreground" />
								<div class="min-w-0 flex-1">
									<p class="truncate text-sm font-medium">
										{invitation.email}
										{#if invitation.expired}
											<Badge variant="outline" class="ml-2">{$t("team.members.expired")}</Badge>
										{/if}
									</p>
									<p class="text-xs text-muted-foreground">{$t(`team.roles.${invitation.role}`)}</p>
								</div>
								{#if canManage(invitation.role)}
									<div class="flex gap-2">
										<Button variant="outline" size="sm" onclick={() => resend(invitation)}>
											{$t("team.members.resend")}
										</Button>
										<Button variant="destructive" size="sm" onclick={() => askRevoke(invitation)}>
											{$t("team.members.revoke")}
										</Button>
									</div>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</Card.Content>
		</Card.Root>
	{/if}
</div>

<Dialog.Root bind:open={inviteOpen}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("team.members.invite_title")}</Dialog.Title>
			<Dialog.Description>{$t("team.members.invite_subtitle")}</Dialog.Description>
		</Dialog.Header>
		<form onsubmit={sendInvite} class="grid gap-4">
			<div class="grid gap-2">
				<Label for="invite-email">{$t("team.members.invite_email")}</Label>
				<Input id="invite-email" type="email" bind:value={inviteEmail} required aria-invalid={Boolean(errors.email)} />
				{#if errors.email}
					<p class="text-sm text-destructive">{errors.email}</p>
				{/if}
			</div>
			<div class="grid gap-2">
				<Label for="invite-role">{$t("team.members.invite_role")}</Label>
				<Select.Root type="single" bind:value={inviteRole}>
					<Select.Trigger class="w-full" id="invite-role">{$t(`team.roles.${inviteRole}`)}</Select.Trigger>
					<Select.Content>
						{#each invitableRoles as role (role)}
							<Select.Item value={role}>{$t(`team.roles.${role}`)}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
				<p class="text-xs text-muted-foreground">{$t(`team.role_help.${inviteRole}`)}</p>
			</div>
			<Dialog.Footer>
				<Button type="submit" disabled={atCap || processing}>{$t("team.members.invite_submit")}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root bind:open={linkOpen}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("team.members.link_title")}</Dialog.Title>
			<Dialog.Description>{$t("team.members.link_body")}</Dialog.Description>
		</Dialog.Header>
		<Input readonly value={lastLink ?? ""} onfocus={(event) => event.currentTarget.select()} />
		<Dialog.Footer>
			<Button onclick={copyLink}>
				<CopyIcon />
				{copied ? $t("team.members.link_copied") : $t("team.members.link_copy")}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root open={confirm !== null} onOpenChange={(open) => !open && (confirm = null)}>
	<Dialog.Content>
		{#if confirm}
			<Dialog.Header>
				<Dialog.Title>{confirm.title}</Dialog.Title>
				<Dialog.Description>{confirm.body}</Dialog.Description>
			</Dialog.Header>
			<Dialog.Footer>
				<Button variant="outline" onclick={() => (confirm = null)}>{$t("team.members.cancel")}</Button>
				<Button variant="destructive" disabled={processing} onclick={() => confirm.run()}>{confirm.action}</Button>
			</Dialog.Footer>
		{/if}
	</Dialog.Content>
</Dialog.Root>
