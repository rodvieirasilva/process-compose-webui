<script lang="ts">
	import type { ProcessState } from '../types';

	let { state }: { state?: ProcessState } = $props();

	const map: Record<string, string> = {
		Running: 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/30',
		Completed: 'bg-sky-500/15 text-sky-600 dark:text-sky-400 border-sky-500/30',
		Failed: 'bg-red-500/15 text-red-600 dark:text-red-400 border-red-500/30',
		Error: 'bg-red-500/15 text-red-600 dark:text-red-400 border-red-500/30',
		Stopped: 'bg-zinc-500/15 text-zinc-600 dark:text-zinc-400 border-zinc-500/30',
		Pending: 'bg-amber-500/15 text-amber-600 dark:text-amber-400 border-amber-500/30',
		Disabled: 'bg-zinc-500/15 text-zinc-500 border-zinc-500/30'
	};

	const dot: Record<string, string> = {
		Running: 'bg-emerald-500',
		Completed: 'bg-sky-500',
		Failed: 'bg-red-500',
		Error: 'bg-red-500',
		Stopped: 'bg-zinc-400',
		Pending: 'bg-amber-500',
		Disabled: 'bg-zinc-400'
	};

	const s = $derived(state ?? 'Unknown');
	const cls = $derived(map[s] ?? map['Stopped']);
	const dotCls = $derived(dot[s] ?? 'bg-zinc-400');
</script>

<span
	class="inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium {cls}"
>
	<span class="h-1.5 w-1.5 rounded-full {dotCls}"></span>
	{s}
</span>
