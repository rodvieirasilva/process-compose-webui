<script lang="ts">
	import { instanceProcessesQuery, clusterQuery } from '../lib/api';
	import type { ProcessInfo } from '../lib/types';
	import GraphView from '../lib/components/GraphView.svelte';

	let {
		onOpen,
		instanceId = 'all'
	}: { onOpen: (name: string, instanceId: string) => void; instanceId?: string } = $props();

	const cluster = clusterQuery();
	const single = $derived(instanceProcessesQuery(instanceId === 'all' ? '' : instanceId));
	const list = $derived.by((): ProcessInfo[] => {
		if (instanceId === 'all') {
			return ($cluster.data?.instances ?? []).flatMap((inst) =>
				(inst.processes ?? []).map((proc) => ({ ...proc, instanceId: inst.id }))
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
				instanceId
			};
		});
	});
</script>

<GraphView
	states={list}
	{instanceId}
	onOpen={(n) =>
		onOpen(
			n,
			(list.find((x) => x.name === n)?.instanceId as string) ??
				(instanceId === 'all' ? 'default' : instanceId)
		)}
/>
