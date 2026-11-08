<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Avatar from "@/components/ui/avatar";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";
	import * as Table from "@/components/ui/table";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Switch } from "@/components/ui/switch";
	import UserIcon from "@lucide/svelte/icons/user";

	let { currentTeam, auth, members, pending = [], slotsUsed = 0, memberLimit = 5, flash = {}, errors = {} } = $props();

	const flags = ["manage_projects", "manage_members", "manage_settings"];

	const canEditPermissions = $derived(currentTeam.isOwner);
	const canRemove = $derived(currentTeam.isOwner || currentTeam.permissions.manage_members);
	const canInvite = $derived(currentTeam.isOwner || currentTeam.permissions.manage_members);
	const atCap = $derived(slotsUsed >= memberLimit);

	let inviteOpen = $state(false);
	let inviteEmail = $state("");
	let inviteFlags = $state({ manage_projects: true, manage_members: false, manage_settings: false });
	let copied = $state(false);

	function setPermission(member, flag, value) {
		router.patch(
			`/teams/${currentTeam.id}/members/${member.id}`,
			{
				manage_projects: flag === "manage_projects" ? value : member.permissions.manage_projects,
				manage_members: flag === "manage_members" ? value : member.permissions.manage_members,
				manage_settings: flag === "manage_settings" ? value : member.permissions.manage_settings,
			},
			{ preserveScroll: true },
		);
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
			{ email: inviteEmail, ...inviteFlags },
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
						{$t("team.members.cap", { values: { used: slotsUsed, limit: memberLimit } })}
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
					{#each flags as flag (flag)}
						<Table.Head class="text-center">{$t(`team.members.flags.${flag}`)}</Table.Head>
					{/each}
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
									<div class="font-medium">
										{member.name || member.email}
										{#if member.isOwner}
											<span class="ml-1 text-xs text-muted-foreground">
												({$t("team.members.owner")})
											</span>
										{/if}
									</div>
									<div class="text-xs text-muted-foreground">{member.email}</div>
								</div>
							</div>
						</Table.Cell>
						{#each flags as flag (flag)}
							<Table.Cell class="text-center">
								<Switch
									checked={member.permissions[flag]}
									disabled={!canEditPermissions || member.isOwner}
									onCheckedChange={(value) => setPermission(member, flag, value)}
								/>
							</Table.Cell>
						{/each}
						<Table.Cell class="text-right">
							{#if member.id === auth.user.id && !member.isOwner}
								<Button variant="outline" size="sm" onclick={leave}>
									{$t("team.members.leave")}
								</Button>
							{:else if canRemove && !member.isOwner}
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
							<Table.Head class="text-right">{$t("team.members.actions")}</Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each pending as invitation (invitation.id)}
							<Table.Row>
								<Table.Cell>{invitation.email}</Table.Cell>
								<Table.Cell class="text-right">
									<Button variant="outline" size="sm" onclick={() => resend(invitation)}>
										{$t("team.members.resend")}
									</Button>
									<Button variant="destructive" size="sm" onclick={() => revoke(invitation)}>
										{$t("team.members.revoke")}
									</Button>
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
			{#each flags as flag (flag)}
				<div class="flex items-center justify-between">
					<Label for={`invite-${flag}`}>{$t(`team.members.flags.${flag}`)}</Label>
					<Switch id={`invite-${flag}`} bind:checked={inviteFlags[flag]} />
				</div>
			{/each}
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
