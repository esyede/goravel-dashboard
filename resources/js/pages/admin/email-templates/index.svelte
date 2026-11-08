<script>
	import { t } from "svelte-i18n";
	import { Badge } from "@/components/ui/badge";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Table from "@/components/ui/table";

	let { templates = [] } = $props();
</script>

<div>
	<h1 class="text-2xl font-semibold">{$t("admin.emailTemplates.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("admin.emailTemplates.subtitle")}</p>
</div>

<Card.Root class="mt-6">
	<Card.Content>
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>{$t("admin.emailTemplates.column_key")}</Table.Head>
					<Table.Head>{$t("admin.emailTemplates.column_locale")}</Table.Head>
					<Table.Head>{$t("admin.emailTemplates.column_subject")}</Table.Head>
					<Table.Head>{$t("admin.emailTemplates.column_status")}</Table.Head>
					<Table.Head class="text-right">{$t("admin.emailTemplates.column_actions")}</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each templates as template (template.id)}
					<Table.Row>
						<Table.Cell class="font-mono text-xs">{template.key}</Table.Cell>
						<Table.Cell class="uppercase">{template.locale}</Table.Cell>
						<Table.Cell class="max-w-xs truncate text-muted-foreground">{template.subject}</Table.Cell>
						<Table.Cell>
							{#if template.customized}
								<Badge>{$t("admin.emailTemplates.status_customized")}</Badge>
							{:else}
								<Badge variant="secondary">{$t("admin.emailTemplates.status_default")}</Badge>
							{/if}
						</Table.Cell>
						<Table.Cell class="text-right">
							<Button variant="outline" size="sm" href={`/admin/email-templates/${template.id}`}>
								{$t("admin.emailTemplates.open")}
							</Button>
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	</Card.Content>
</Card.Root>
