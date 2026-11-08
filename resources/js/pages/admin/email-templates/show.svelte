<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import { Textarea } from "@/components/ui/textarea";
	import * as Card from "@/components/ui/card";
	import * as Dialog from "@/components/ui/dialog";

	let { template = {}, preview = "", errors = {} } = $props();

	// svelte-ignore state_referenced_locally
	let subject = $state(template.subject);
	// svelte-ignore state_referenced_locally
	let body = $state(template.bodyHtml);

	let resetOpen = $state(false);

	function save(event) {
		event.preventDefault();
		router.patch(`/admin/email-templates/${template.id}`, { subject, body_html: body });
	}

	function sendTest() {
		router.post(`/admin/email-templates/${template.id}/test`);
	}

	function reset() {
		router.post(`/admin/email-templates/${template.id}/reset`, {}, { onSuccess: () => (resetOpen = false) });
	}
</script>

<div class="flex items-start justify-between gap-4">
	<div>
		<h1 class="text-2xl font-semibold">{$t("admin.emailTemplates.show_title")}</h1>
		<p class="mt-1 flex items-center gap-2 text-sm text-muted-foreground">
			<span class="font-mono text-xs">{template.key}</span>
			<Badge variant="secondary" class="uppercase">{template.locale}</Badge>
			{#if template.customized}
				<Badge>{$t("admin.emailTemplates.status_customized")}</Badge>
			{:else}
				<Badge variant="secondary">{$t("admin.emailTemplates.status_default")}</Badge>
			{/if}
		</p>
	</div>
	<div class="flex items-center gap-2">
		<Button variant="outline" onclick={sendTest}>{$t("admin.emailTemplates.test")}</Button>
		<Dialog.Root bind:open={resetOpen}>
			<Dialog.Trigger>
				{#snippet child({ props })}
					<Button variant="destructive" {...props}>{$t("admin.emailTemplates.reset")}</Button>
				{/snippet}
			</Dialog.Trigger>
			<Dialog.Content>
				<Dialog.Header>
					<Dialog.Title>{$t("admin.emailTemplates.reset_title")}</Dialog.Title>
					<Dialog.Description>{$t("admin.emailTemplates.reset_confirm")}</Dialog.Description>
				</Dialog.Header>
				<Dialog.Footer>
					<Button variant="outline" onclick={() => (resetOpen = false)}>{$t("admin.emailTemplates.cancel")}</Button>
					<Button variant="destructive" onclick={reset}>{$t("admin.emailTemplates.reset")}</Button>
				</Dialog.Footer>
			</Dialog.Content>
		</Dialog.Root>
	</div>
</div>

<div class="mt-6 grid gap-6 lg:grid-cols-2">
	<form onsubmit={save} class="grid gap-4">
		<Card.Root>
			<Card.Header>
				<Card.Title>{$t("admin.emailTemplates.editor_title")}</Card.Title>
			</Card.Header>
			<Card.Content class="grid gap-4">
				<div class="grid gap-2">
					<Label for="subject">{$t("admin.emailTemplates.field_subject")}</Label>
					<Input id="subject" bind:value={subject} required />
					{#if errors.subject}
						<p class="text-sm text-destructive">{$t(errors.subject)}</p>
					{/if}
				</div>
				<div class="grid gap-2">
					<Label for="body">{$t("admin.emailTemplates.field_body")}</Label>
					<Textarea id="body" bind:value={body} rows={14} class="font-mono text-xs" required />
					{#if errors.body}
						<p class="text-sm text-destructive">{$t(errors.body)}</p>
					{/if}
				</div>
				<div>
					<p class="text-sm font-medium">{$t("admin.emailTemplates.placeholders_title")}</p>
					<p class="text-xs text-muted-foreground">{$t("admin.emailTemplates.placeholders_hint")}</p>
					<div class="mt-2 flex flex-wrap gap-1">
						{#each template.placeholders || [] as name (name)}
							<Badge variant="outline" class="font-mono text-xs">{`{{${name}}}`}</Badge>
						{/each}
					</div>
				</div>
			</Card.Content>
		</Card.Root>
		<div>
			<Button type="submit">{$t("admin.emailTemplates.save")}</Button>
		</div>
	</form>

	<Card.Root>
		<Card.Header>
			<Card.Title>{$t("admin.emailTemplates.preview_title")}</Card.Title>
			<Card.Description>{$t("admin.emailTemplates.preview_hint")}</Card.Description>
		</Card.Header>
		<Card.Content>
			<iframe title="preview" srcdoc={preview} class="h-[36rem] w-full rounded-md border bg-white"></iframe>
		</Card.Content>
	</Card.Root>
</div>
