<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import * as Card from "@/components/ui/card";
	import * as Table from "@/components/ui/table";
	import * as Dialog from "@/components/ui/dialog";
	import FileIcon from "@lucide/svelte/icons/file-text";
	import DownloadIcon from "@lucide/svelte/icons/download";
	import TrashIcon from "@lucide/svelte/icons/trash-2";

	let { files = [] } = $props();

	function formatSize(bytes) {
		if (bytes >= 1024 * 1024) {
			return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
		}
		if (bytes >= 1024) {
			return `${(bytes / 1024).toFixed(1)} KB`;
		}
		return `${bytes} B`;
	}

	function destroy(name) {
		router.delete(`/admin/logs/${name}`);
	}
</script>

<div>
	<h1 class="text-2xl font-semibold">{$t("admin.logs.title")}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{$t("admin.logs.subtitle")}</p>
</div>

<Card.Root class="mt-6">
	<Card.Content>
		{#if files.length === 0}
			<p class="text-sm text-muted-foreground">{$t("admin.logs.empty")}</p>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>{$t("admin.logs.column_file")}</Table.Head>
						<Table.Head>{$t("admin.logs.column_size")}</Table.Head>
						<Table.Head>{$t("admin.logs.column_modified")}</Table.Head>
						<Table.Head class="text-right">{$t("admin.logs.column_actions")}</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each files as file (file.name)}
						<Table.Row>
							<Table.Cell>
								<a href={`/admin/logs/${file.name}`} class="flex items-center gap-2 font-medium hover:underline">
									<FileIcon class="size-4 text-muted-foreground" />
									{file.name}
								</a>
							</Table.Cell>
							<Table.Cell class="text-muted-foreground">{formatSize(file.size)}</Table.Cell>
							<Table.Cell class="text-muted-foreground">{file.modified}</Table.Cell>
							<Table.Cell class="text-right">
								<div class="flex items-center justify-end gap-2">
									<Button href={`/admin/logs/${file.name}/download`} variant="outline" size="sm" download>
										<DownloadIcon />
										{$t("admin.logs.download")}
									</Button>
									<Dialog.Root>
										<Dialog.Trigger>
											{#snippet child({ props })}
												<Button variant="destructive" size="sm" {...props}>
													<TrashIcon />
													{$t("admin.logs.delete")}
												</Button>
											{/snippet}
										</Dialog.Trigger>
										<Dialog.Content>
											<Dialog.Header>
												<Dialog.Title>{$t("admin.logs.delete_title")}</Dialog.Title>
												<Dialog.Description>
													{$t("admin.logs.delete_confirm", { values: { file: file.name } })}
												</Dialog.Description>
											</Dialog.Header>
											<Dialog.Footer>
												<Dialog.Close>
													{#snippet child({ props })}
														<Button variant="outline" {...props}>{$t("admin.logs.cancel")}</Button>
													{/snippet}
												</Dialog.Close>
												<Button variant="destructive" onclick={() => destroy(file.name)}>
													{$t("admin.logs.delete")}
												</Button>
											</Dialog.Footer>
										</Dialog.Content>
									</Dialog.Root>
								</div>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Card.Content>
</Card.Root>
