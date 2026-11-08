<script>
	import { t } from "svelte-i18n";
	import { router } from "@inertiajs/svelte";
	import { Button } from "@/components/ui/button";
	import { Input } from "@/components/ui/input";
	import { Label } from "@/components/ui/label";
	import * as Card from "@/components/ui/card";

	let code = $state("");
	let useRecovery = $state(false);

	function submit(event) {
		event.preventDefault();
		router.post("/login/2fa", { code, use_recovery: useRecovery ? "1" : "" });
	}
</script>

<div class="flex min-h-screen items-center justify-center px-4">
	<Card.Root class="w-full max-w-sm">
		<Card.Header>
			<Card.Title>{$t("auth.two_factor.title")}</Card.Title>
			<Card.Description>
				{useRecovery ? $t("auth.two_factor.recovery_hint") : $t("auth.two_factor.subtitle")}
			</Card.Description>
		</Card.Header>
		<Card.Content>
			<form onsubmit={submit} class="grid gap-4">
				<div class="grid gap-2">
					<Label for="code">
						{useRecovery ? $t("auth.two_factor.recovery_label") : $t("auth.two_factor.code_label")}
					</Label>
					<Input
						id="code"
						name="code"
						bind:value={code}
						autocomplete="one-time-code"
						class={useRecovery ? "" : "text-center tracking-widest"}
						required
					/>
				</div>
				<label class="flex items-center gap-2 text-sm">
					<input type="checkbox" bind:checked={useRecovery} />
					{$t("auth.two_factor.use_recovery")}
				</label>
				<Button type="submit">{$t("auth.two_factor.submit")}</Button>
			</form>
		</Card.Content>
	</Card.Root>
</div>
