<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import PageTitle from "@/components/app/page-title.svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";

	let { invitation } = $props();

	function accept() {
		router.post(`/invitations/${invitation.token}/accept`);
	}

	function decline() {
		router.post(`/invitations/${invitation.token}/decline`);
	}
</script>

<PageTitle title={$t("invitation.show.title", { values: { team: invitation.teamName } })} />

<Card.Header>
	<Card.Title class="text-lg">{$t("invitation.show.title", { values: { team: invitation.teamName } })}</Card.Title>
	<Card.Description>
		{$t("invitation.show.subtitle", { values: { email: invitation.email } })}
	</Card.Description>
</Card.Header>
<Card.Content>
	<div class="rounded-lg border bg-muted/40 p-3">
		<h3 class="text-sm font-medium">{$t("invitation.show.permissions_title")}</h3>
		<div class="mt-2 flex flex-wrap items-center gap-2">
			<Badge variant="secondary">{$t(`team.roles.${invitation.role}`)}</Badge>
			<span class="text-sm text-muted-foreground">{$t(`team.role_help.${invitation.role}`)}</span>
		</div>
	</div>

	{#if invitation.mismatch}
		<p class="mt-6 rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
			{$t("invitation.show.mismatch", { values: { email: invitation.viewerEmail } })}
		</p>
	{:else if invitation.hasTeam}
		<p class="mt-6 rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{$t("invitation.show.has_team")}</p>
	{:else if invitation.viewerEmail}
		<Button class="mt-6 w-full" onclick={accept}>{$t("invitation.show.accept_cta")}</Button>
	{:else}
		<Button class="mt-6 w-full" href="/login">{$t("invitation.show.login_cta")}</Button>
	{/if}

	{#if !invitation.mismatch}
		<Button variant="outline" class="mt-2 w-full" onclick={decline}>{$t("invitation.show.decline_cta")}</Button>
	{/if}
</Card.Content>
