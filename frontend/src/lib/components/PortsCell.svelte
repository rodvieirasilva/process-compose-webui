<script lang="ts">
	import { portsMapQuery } from '../api';

	let {
		name,
		instanceId = 'default',
		ports
	}: { name: string; instanceId?: string; ports?: number[] | string[] | string } = $props();

	// One shared query per instance (TanStack dedupes the rows); the BFF does
	// the per-process fan-out and caches it, so there is no N+1 from the browser.
	const query = $derived(portsMapQuery(instanceId));

	const text = $derived.by(() => {
		if (ports != null) return Array.isArray(ports) ? ports.join(', ') : String(ports);
		const found = $query.data?.[name];
		if (found?.length) return found.join(', ');
		return $query.isPending ? '…' : '—';
	});
</script>

<span class="font-mono text-xs">{text}</span>
