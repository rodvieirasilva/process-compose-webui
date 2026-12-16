<script lang="ts" module>
	import { writable } from 'svelte/store';

	export interface Toast {
		id: number;
		kind: 'error' | 'success' | 'info';
		message: string;
	}

	let nextId = 1;
	export const toasts = writable<Toast[]>([]);

	export function toast(kind: Toast['kind'], message: string) {
		const id = nextId++;
		toasts.update((t) => [...t, { id, kind, message }]);
		setTimeout(() => toasts.update((t) => t.filter((x) => x.id !== id)), 5000);
	}
</script>

<script lang="ts">
	import { X } from 'lucide-svelte';
</script>

<div
	class="pointer-events-none fixed bottom-4 right-4 z-[100] flex w-[calc(100vw-2rem)] max-w-sm flex-col gap-2"
>
	{#each $toasts as t (t.id)}
		<div
			class="card pointer-events-auto flex items-start gap-2 px-3 py-2.5 text-sm shadow-lg"
			class:border-red-500={t.kind === 'error'}
			role="alert"
		>
			<span
				class="mt-0.5 h-2 w-2 shrink-0 rounded-full {t.kind === 'error'
					? 'bg-red-500'
					: t.kind === 'success'
						? 'bg-emerald-500'
						: 'bg-sky-500'}"
			></span>
			<span class="flex-1 break-words">{t.message}</span>
			<button
				class="text-muted-foreground hover:text-foreground"
				aria-label="Dismiss"
				onclick={() => toasts.update((list) => list.filter((x) => x.id !== t.id))}
			>
				<X class="h-4 w-4" />
			</button>
		</div>
	{/each}
</div>
