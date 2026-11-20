<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as Avatar from "@/components/ui/avatar";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import * as Select from "@/components/ui/select";
	import * as Table from "@/components/ui/table";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import UserIcon from "@lucide/svelte/icons/user";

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

	const isOwner = $derived(currentTeam.isOwner);
	const isAdmin = $derived(currentTeam.role === "admin");
	const canInvite = $derived(isOwner || currentTeam.permissions.manage_members);
	const atCap = $derived(slotsUsed >= inviteLimit);
	// The owner hands out any role; admins only editor/viewer (server enforces the same).
	const invitableRoles = $derived(isOwner ? roles : roles.filter((role) => role !== "admin"));

	let inviteOpen = $state(false);
	let inviteEmail = $state("");
	let inviteRole = $state("editor");
	let copied = $state(false);

	// Owner removes anyone but themselves; admins remove editors and viewers.
	function canManage(role) {
		if (role === "owner") {
			return false;
		}

		return isOwner || (isAdmin && role !== "admin");
	}

	function setRole(member, role) {
		if (role === member.role) {
			return;
		}
		router.patch(`/teams/${currentTeam.id}/members/${member.id}`, { role }, { preserveScroll: true });
	}

	function remove(member) {
		router.delete(`/teams/${currentTeam.id}/members/${member.id}`);
	}

	function leave() {
		router.delete(`/teams/${currentTeam.id}/members/${auth.user.id}`);
	}

	function sendInvite(event) {
		event.preventDefault();
		router.post(
			`/teams/${currentTeam.id}/invitations`,
			{ email: inviteEmail, role: inviteRole },
			{
				onSuccess: () => {
					inviteOpen = false;
					inviteEmail = "";
				},
			},
		);
	}

	function resend(invitation) {
		router.post(`/teams/${currentTeam.id}/invitations/${invitation.id}/resend`, {}, { preserveScroll: true });
	}

	function revoke(invitation) {
		router.delete(`/teams/${currentTeam.id}/invitations/${invitation.id}`, { preserveScroll: true });
	}

	function copyLink() {
		navigator.clipboard.writeText(flash.inviteLink).then(() => {
			copied = true;
		});
	}
</script>

<Card.Root>
	<Card.Header>
		<div class="flex items-start justify-between gap-4">
			<div>
				<Card.Title>{$t("team.members.title")}</Card.Title>
				<Card.Description>{$t("team.members.subtitle")}</Card.Description>
			</div>
			{#if canInvite}
				<div class="flex items-center gap-3">
					<span class="text-sm text-muted-foreground">
						{$t("team.members.cap", { values: { used: slotsUsed, limit: inviteLimit } })}
					</span>
					<Button onclick={() => (inviteOpen = true)} disabled={atCap}>
						{$t("team.members.invite")}
					</Button>
				</div>
			{/if}
		</div>
	</Card.Header>
	<Card.Content>
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>{$t("team.members.member")}</Table.Head>
					<Table.Head>{$t("team.members.role")}</Table.Head>
					<Table.Head class="text-right">{$t("team.members.actions")}</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each members as member (member.id)}
					<Table.Row>
						<Table.Cell>
							<div class="flex items-center gap-3">
								<Avatar.Root class="size-8">
									<Avatar.Fallback>
										<UserIcon class="size-4" />
									</Avatar.Fallback>
								</Avatar.Root>
								<div>
									<div class="font-medium">{member.name || member.email}</div>
									<div class="text-xs text-muted-foreground">{member.email}</div>
								</div>
							</div>
						</Table.Cell>
						<Table.Cell>
							{#if isOwner && !member.isOwner}
								<Select.Root type="single" value={member.role} onValueChange={(value) => setRole(member, value)}>
									<Select.Trigger class="w-36">{$t(`team.roles.${member.role}`)}</Select.Trigger>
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
						</Table.Cell>
						<Table.Cell class="text-right">
							{#if member.id === auth.user.id && !member.isOwner}
								<Button variant="outline" size="sm" onclick={leave}>
									{$t("team.members.leave")}
								</Button>
							{:else if canManage(member.role)}
								<Button variant="destructive" size="sm" onclick={() => remove(member)}>
									{$t("team.members.remove")}
								</Button>
							{/if}
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>

		{#if canInvite}
			<hr class="my-6 border-t" />
			<h3 class="text-sm font-medium">{$t("team.members.pending_title")}</h3>
			{#if pending.length === 0}
				<p class="mt-2 text-sm text-muted-foreground">{$t("team.members.pending_empty")}</p>
			{:else}
				<Table.Root class="mt-3">
					<Table.Header>
						<Table.Row>
							<Table.Head>{$t("team.members.invite_email")}</Table.Head>
							<Table.Head>{$t("team.members.pending_role")}</Table.Head>
							<Table.Head class="text-right">{$t("team.members.actions")}</Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each pending as invitation (invitation.id)}
							<Table.Row>
								<Table.Cell>
									{invitation.email}
									{#if invitation.expired}
										<Badge variant="outline" class="ml-2">{$t("team.members.expired")}</Badge>
									{/if}
								</Table.Cell>
								<Table.Cell>{$t(`team.roles.${invitation.role}`)}</Table.Cell>
								<Table.Cell class="text-right">
									{#if canManage(invitation.role)}
										<Button variant="outline" size="sm" onclick={() => resend(invitation)}>
											{$t("team.members.resend")}
										</Button>
										<Button variant="destructive" size="sm" onclick={() => revoke(invitation)}>
											{$t("team.members.revoke")}
										</Button>
									{/if}
								</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			{/if}
		{/if}
	</Card.Content>
</Card.Root>

<Dialog.Root bind:open={inviteOpen}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{$t("team.members.invite_title")}</Dialog.Title>
			<Dialog.Description>{$t("team.members.invite_subtitle")}</Dialog.Description>
		</Dialog.Header>
		<form onsubmit={sendInvite} class="grid gap-4">
			<div class="grid gap-2">
				<Label for="invite-email">{$t("team.members.invite_email")}</Label>
				<Input id="invite-email" type="email" bind:value={inviteEmail} required />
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
			<Button type="submit" disabled={atCap}>{$t("team.members.invite_submit")}</Button>
		</form>
	</Dialog.Content>
</Dialog.Root>

{#if flash.inviteLink}
	<Dialog.Root open={true}>
		<Dialog.Content>
			<Dialog.Header>
				<Dialog.Title>{$t("team.members.link_title")}</Dialog.Title>
				<Dialog.Description>{$t("team.members.link_body")}</Dialog.Description>
			</Dialog.Header>
			<Input readonly value={flash.inviteLink} />
			<Dialog.Footer>
				<Button onclick={copyLink}>
					{copied ? $t("team.members.link_copied") : $t("team.members.link_copy")}
				</Button>
			</Dialog.Footer>
		</Dialog.Content>
	</Dialog.Root>
{/if}
