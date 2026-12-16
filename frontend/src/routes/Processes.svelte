<script lang="ts">
	import { instanceProcessesQuery, clusterQuery, uiQuery, formatUptime } from '../lib/api';
	import type { ProcessInfo } from '../lib/types';
	import ProcessTable from '../lib/components/ProcessTable.svelte';
	import { uiParams } from '../lib/urlState.svelte';

	let {
		search,
		onOpen,
		onStopRequest,
		instanceId = 'all'
	}: {
		search: string;
		onOpen: (name: string, instanceId: string) => void;
		onStopRequest: (name: string, instanceId: string) => void;
		instanceId?: string;
	} = $props();

	const cluster = clusterQuery();
	const ui = uiQuery();
	const single = $derived(instanceProcessesQuery(instanceId === 'all' ? '' : instanceId));
	const processes = $derived(instanceId === 'all' ? cluster : single);

	let filter: 'all' | 'Running' | 'Stopped' | 'Failed' = $derived(uiParams.state);

	const list = $derived.by((): ProcessInfo[] => {
		if (instanceId === 'all') {
			const c = $cluster.data;
			if (!c) return [];
			return c.instances.flatMap((inst) =>
				(inst.processes ?? []).map((proc) => ({
					...proc,
					instanceId: inst.id,
					instanceLabel: inst.label
				}))
			);
		}
		const d = $single.data as
			ProcessInfo[] | { data?: ProcessInfo[] } | Record<string, ProcessInfo> | undefined;
		if (!d) return [];
		const arr: ProcessInfo[] = Array.isArray(d)
			? d
			: Array.isArray((d as { data?: ProcessInfo[] }).data)
				? (d as { data: ProcessInfo[] }).data
				: Object.entries(d as Record<string, ProcessInfo>).map(([name, proc]) => ({
						...proc,
						name
					}));
		return arr.map((proc) => {
			const rec = proc as ProcessInfo & { status?: string; age?: number };
			return {
				...rec,
				state: rec.state ?? rec.status ?? 'Unknown',
				namespace: Array.isArray(rec.namespace) ? rec.namespace[0] : rec.namespace,
				uptime:
					rec.uptime ??
					(typeof rec.age === 'number' && rec.age > 0 ? Math.floor(rec.age / 1e9) : undefined),
				instanceId
			};
		});
	});

	const instanceErrors = $derived.by(() => {
		if (instanceId !== 'all') return [];
		return ($cluster.data?.instances ?? []).filter((i) => !i.reachable || i.error);
	});

	const counts = $derived({
		running: list.filter((p) => p.state === 'Running').length,
		stopped: list.filter((p) => p.state === 'Stopped' || p.state === 'Completed').length,
		failed: list.filter((p) => p.state === 'Failed' || p.state === 'Error').length
	});
	const highlightName = $derived($ui.data?.highlight_process || '');
	const highlightProc = $derived(
		highlightName ? list.find((p) => p.name === highlightName) : undefined
	);
	const highlightLabel = $derived(
		highlightName ? $ui.data?.highlight_label || `${highlightName} uptime` : 'Total'
	);
</script>

<div class="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
	<div class="card p-4">
		<div class="text-xs text-muted-foreground">Running</div>
		<div class="mt-1 text-2xl font-semibold text-emerald-600 dark:text-emerald-400">
			{counts.running}
		</div>
	</div>
	<div class="card p-4">
		<div class="text-xs text-muted-foreground">Stopped</div>
		<div class="mt-1 text-2xl font-semibold">{counts.stopped}</div>
	</div>
	<div class="card p-4">
		<div class="text-xs text-muted-foreground">Failed</div>
		<div
			class="mt-1 text-2xl font-semibold {counts.failed ? 'text-red-600 dark:text-red-400' : ''}"
		>
			{counts.failed}
		</div>
	</div>
	<div class="card p-4">
		<div class="text-xs text-muted-foreground">{highlightLabel}</div>
		<div class="mt-1 text-2xl font-semibold">
			{highlightName ? formatUptime(highlightProc?.uptime) : list.length}
		</div>
	</div>
</div>

<div class="mb-3 flex flex-wrap items-center gap-2">
	<div
		class="flex rounded-xl border border-border bg-card p-0.5"
		role="tablist"
		aria-label="Filter processes"
	>
		{#each [['all', 'All'], ['Running', 'Running'], ['Stopped', 'Stopped'], ['Failed', 'Failed']] as [v, label]}
			<button
				class="rounded-lg px-3 py-1.5 text-sm {filter === v
					? 'bg-muted font-medium text-foreground'
					: 'text-muted-foreground'}"
				onclick={() => (uiParams.state = v as typeof filter)}
			>
				{label}
			</button>
		{/each}
	</div>
	<div class="ml-auto flex items-center gap-2">
		{#if $processes.isError}
			<span class="text-xs text-red-600 dark:text-red-400">
				process-compose unreachable — retrying
			</span>
		{/if}
		{#each instanceErrors as inst (inst.id)}
			<span class="text-xs text-amber-600 dark:text-amber-400">
				{inst.label}: {inst.error ?? 'unreachable'}
			</span>
		{/each}
	</div>
</div>

{#if $processes.isPending}
	<div class="card p-8 text-center text-sm text-muted-foreground">Loading processes…</div>
{:else if $processes.isError}
	<div class="card border-red-500/40 p-8 text-center text-sm">
		<p class="font-medium text-red-600 dark:text-red-400">Could not reach process-compose</p>
		<p class="mt-1 text-muted-foreground">
			Check that process-compose is running on port 18080 and the token matches.
		</p>
	</div>
{:else}
	<ProcessTable
		processes={list}
		{filter}
		{search}
		onOpen={(n, iid) => onOpen(n, iid ?? instanceId)}
		onStopRequest={(n, iid) => onStopRequest(n, iid ?? instanceId)}
	/>
{/if}
