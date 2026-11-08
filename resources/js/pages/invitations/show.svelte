<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";

	let { invitation } = $props();

	const flags = ["manage_projects", "manage_members", "manage_settings"];

	function accept() {
		router.post(`/invitations/${invitation.token}/accept`);
	}
</script>

<Card.Root class="mx-auto max-w-md">
	<Card.Header>
		<Card.Title>{$t("invitation.show.title", { values: { team: invitation.teamName } })}</Card.Title>
		<Card.Description>
			{$t("invitation.show.subtitle", { values: { email: invitation.email } })}
		</Card.Description>
	</Card.Header>
	<Card.Content>
		<h3 class="text-sm font-medium">{$t("invitation.show.permissions_title")}</h3>
		<div class="mt-2 flex flex-wrap gap-2">
			{#each flags as flag (flag)}
				{#if invitation.permissions[flag]}
					<Badge variant="secondary">{$t(`team.members.flags.${flag}`)}</Badge>
				{/if}
			{/each}
		</div>

		{#if invitation.mismatch}
			<p class="mt-6 text-sm text-destructive">
				{$t("invitation.show.mismatch", { values: { email: invitation.viewerEmail } })}
			</p>
		{:else if invitation.viewerEmail}
			<Button class="mt-6 w-full" onclick={accept}>{$t("invitation.show.accept_cta")}</Button>
		{:else}
			<Button class="mt-6 w-full" href="/login">{$t("invitation.show.login_cta")}</Button>
		{/if}
	</Card.Content>
</Card.Root>
