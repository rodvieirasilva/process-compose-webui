<script lang="ts">
	import { Play, RotateCw, Square, ScrollText } from 'lucide-svelte';
	import type { ProcessInfo } from '../types';
	import { formatUptime, processActionMutation } from '../api';
	import StatePill from './StatePill.svelte';
	import { toast } from './Toasts.svelte';

	let {
		processes,
		filter,
		search,
		onOpen,
		onStopRequest
	}: {
		processes: ProcessInfo[];
		filter: 'all' | 'Running' | 'Stopped' | 'Failed';
		search: string;
		onOpen: (name: string, instanceId?: string) => void;
		onStopRequest: (name: string, instanceId?: string) => void;
	} = $props();

	const action = processActionMutation();

	const grouped = $derived.by(() => {
		const q = search.trim().toLowerCase();
		const list = processes.filter((p) => {
			if (filter === 'Running' && p.state !== 'Running') return false;
			if (filter === 'Stopped' && p.state !== 'Stopped' && p.state !== 'Completed') return false;
			if (filter === 'Failed' && p.state !== 'Failed' && p.state !== 'Error') return false;
			if (q) {
				const hay = `${p.name} ${p.command ?? ''}`.toLowerCase();
				if (!hay.includes(q)) return false;
			}
			return true;
		});
		const groups = new Map<string, ProcessInfo[]>();
		for (const p of list) {
			const ns = (p.namespace as string) || 'default';
			if (!groups.has(ns)) groups.set(ns, []);
			groups.get(ns)!.push(p);
		}
		return [...groups.entries()];
	});

	function doAction(name: string, act: 'start' | 'restart' | 'stop') {
		$action.mutate(
			{ name, action: act },
			{
				onError: (e) => toast('error', `${act} ${name} failed: ${e.message}`)
			}
		);
	}

	function portsText(p: ProcessInfo): string {
		if (!p.ports) return '—';
		return Array.isArray(p.ports) ? p.ports.join(', ') : String(p.ports);
	}
</script>

{#if grouped.length === 0}
	<div class="card p-8 text-center text-sm text-muted-foreground">
		No processes match. Start the stack (adguard + process-compose-webui) and check back.
	</div>
{:else}
	{#each grouped as [ns, list] (ns)}
		<div class="card overflow-hidden">
			<div
				class="border-b border-border bg-muted/40 px-4 py-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground"
			>
				Namespace: {ns}
			</div>
			<div class="overflow-x-auto">
				<table class="w-full min-w-[720px] text-left text-sm">
					<thead>
						<tr class="border-b border-border text-xs text-muted-foreground">
							<th class="px-4 py-2 font-medium">Name</th>
							<th class="px-2 py-2 font-medium">State</th>
							<th class="px-2 py-2 font-medium">PID</th>
							<th class="px-2 py-2 font-medium">Uptime</th>
							<th class="px-2 py-2 font-medium">Restarts</th>
							<th class="px-2 py-2 font-medium">Ports</th>
							<th class="px-2 py-2 font-medium">Health</th>
							<th class="px-4 py-2 text-right font-medium">Actions</th>
						</tr>
					</thead>
					<tbody>
						{#each list as p (p.name)}
							{@const crashed = p.state === 'Failed' || p.state === 'Error'}
							<tr
								class="cursor-pointer border-b border-border last:border-0 hover:bg-muted/50"
								onclick={() => onOpen(p.name, p.instanceId)}
							>
								<td class="px-4 py-2.5">
									<div class="font-mono font-medium">{p.name}</div>
									{#if crashed && (p.error || p.stderr_tail)}
										<div
											class="mt-0.5 max-w-md truncate text-xs text-red-600 dark:text-red-400"
											title={p.error ?? p.stderr_tail}
										>
											{p.error ?? p.stderr_tail}
										</div>
									{/if}
								</td>
								<td class="px-2 py-2.5"><StatePill state={p.state} /></td>
								<td class="px-2 py-2.5 font-mono text-xs">{p.pid ?? '—'}</td>
								<td class="px-2 py-2.5">{formatUptime(p.uptime)}</td>
								<td class="px-2 py-2.5">{p.restarts ?? '—'}</td>
								<td class="px-2 py-2.5 font-mono text-xs">{portsText(p)}</td>
								<td class="px-2 py-2.5">{p.health ?? '—'}</td>
								<td class="px-4 py-2.5">
									<div class="flex justify-end gap-1">
										<button
											class="rounded-lg border border-border p-1.5 hover:bg-muted disabled:opacity-40"
											disabled={p.state === 'Running'}
											aria-label="Start {p.name}"
											title="Start"
											onclick={(e) => {
												e.stopPropagation();
												doAction(p.name, 'start');
											}}
										>
											<Play class="h-4 w-4" />
										</button>
										<button
											class="rounded-lg border border-border p-1.5 hover:bg-muted"
											aria-label="Restart {p.name}"
											title="Restart"
											onclick={(e) => {
												e.stopPropagation();
												doAction(p.name, 'restart');
											}}
										>
											<RotateCw class="h-4 w-4" />
										</button>
										<button
											class="rounded-lg border border-border p-1.5 hover:bg-muted disabled:opacity-40"
											disabled={p.state === 'Stopped'}
											aria-label="Stop {p.name}"
											title="Stop"
											onclick={(e) => {
												e.stopPropagation();
												onStopRequest(p.name, p.instanceId);
											}}
										>
											<Square class="h-4 w-4" />
										</button>
										<button
											class="rounded-lg border border-border p-1.5 hover:bg-muted"
											aria-label="Logs for {p.name}"
											title="Logs"
											onclick={(e) => {
												e.stopPropagation();
												onOpen(p.name);
											}}
										>
											<ScrollText class="h-4 w-4" />
										</button>
									</div>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		</div>
	{/each}
{/if}
