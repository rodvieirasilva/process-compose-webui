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
		const d = $single.data;
		if (!d) return [];
		if (Array.isArray(d)) return d;
		return Object.entries(d).map(([name, proc]) => ({ ...(proc as ProcessInfo), name }));
	});
</script>

<GraphView
	states={list}
	onOpen={(n) => onOpen(n, (list.find((x) => x.name === n)?.instanceId as string) ?? instanceId)}
/>
