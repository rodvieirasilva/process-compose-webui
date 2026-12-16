<script lang="ts">
	import { Dialog } from 'bits-ui';

	let {
		open = $bindable(false),
		title,
		description,
		confirmLabel = 'Confirm',
		onConfirm
	}: {
		open: boolean;
		title: string;
		description: string;
		confirmLabel?: string;
		onConfirm: () => void;
	} = $props();
</script>

<Dialog.Root bind:open>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-black/50 backdrop-blur-sm" />
		<Dialog.Content
			class="card fixed left-1/2 top-1/2 z-50 w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 p-5 shadow-xl"
		>
			<Dialog.Title class="text-base font-semibold">{title}</Dialog.Title>
			<Dialog.Description class="mt-1 text-sm text-muted-foreground">
				{description}
			</Dialog.Description>
			<div class="mt-5 flex justify-end gap-2">
				<Dialog.Close
					class="rounded-xl border border-border bg-card px-3 py-1.5 text-sm hover:bg-muted"
				>
					Cancel
				</Dialog.Close>
				<button
					class="rounded-xl bg-destructive px-3 py-1.5 text-sm font-medium text-white hover:opacity-90"
					onclick={() => {
						open = false;
						onConfirm();
					}}
				>
					{confirmLabel}
				</button>
			</div>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
