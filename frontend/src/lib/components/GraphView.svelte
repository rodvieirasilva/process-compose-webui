<script lang="ts">
	import { graphQuery } from '../api';
	import type { ProcessInfo } from '../types';

	let {
		states,
		onOpen,
		instanceId = 'all'
	}: { states: ProcessInfo[]; onOpen: (name: string) => void; instanceId?: string } = $props();

	// process-compose's graph endpoint is per instance; in "All instances" show
	// the first (default) instance, which is what the legacy routes point at.
	const graphInstance = $derived(
		instanceId === 'all' ? (states[0]?.instanceId ?? 'default') : instanceId
	);
	const graph = $derived(graphQuery(graphInstance));

	type RawNode = Record<string, any>;

	// process-compose returns nodes either as an array or as a nested map of
	// { name: { process_status, depends_on: { dep: { ... } } } }.
	function flatten(g: Record<string, any> | undefined): {
		names: string[];
		links: { from: string; to: string }[];
		state: Map<string, string>;
	} {
		const out = {
			names: [] as string[],
			links: [] as { from: string; to: string }[],
			state: new Map<string, string>()
		};
		const seen = new Set<string>();
		const add = (name: string, node: RawNode | undefined) => {
			const st = node?.process_status ?? node?.status;
			if (st) out.state.set(name, String(st));
			if (seen.has(name)) return;
			seen.add(name);
			out.names.push(name);
			const deps = node?.depends_on;
			if (deps && typeof deps === 'object') {
				for (const [dep, info] of Object.entries(deps as Record<string, RawNode>)) {
					out.links.push({ from: dep, to: name });
					add(dep, info);
				}
			}
		};
		const source = Array.isArray(g?.nodes)
			? undefined
			: ((g?.nodes ?? g?.processes) as Record<string, RawNode> | undefined);
		if (source && typeof source === 'object')
			for (const [name, node] of Object.entries(source)) add(name, node);
		return out;
	}

	const flat = $derived(flatten($graph.data as Record<string, any> | undefined));
	// The graph endpoint is per instance; in "All instances" it shows the default
	// one, so only that instance's processes belong in the picture.
	const visible = $derived(
		states.filter((p) => instanceId !== 'all' || p.instanceId === graphInstance)
	);
	const stateByName = $derived(new Map(visible.map((p) => [p.name, p.state ?? 'Unknown'])));

	// Layered DAG: every process is a node (even isolated ones), the column is
	// its dependency depth, so arrows always go left-to-right.
	const layout = $derived.by(() => {
		const names = [...new Set([...flat.names, ...visible.map((p) => p.name)])];
		const incoming = new Map<string, string[]>();
		for (const n of names) incoming.set(n, []);
		for (const l of flat.links) {
			if (!incoming.has(l.to)) incoming.set(l.to, []);
			incoming.get(l.to)!.push(l.from);
		}
		const depth = new Map<string, number>();
		const visiting = new Set<string>();
		const d = (n: string): number => {
			const known = depth.get(n);
			if (known !== undefined) return known;
			if (visiting.has(n)) return 0; // cycle guard
			visiting.add(n);
			const deps = incoming.get(n) ?? [];
			const v = deps.length ? 1 + Math.max(...deps.map(d)) : 0;
			visiting.delete(n);
			depth.set(n, v);
			return v;
		};
		for (const n of names) d(n);

		const byLayer = new Map<number, string[]>();
		for (const n of names) {
			const layer = depth.get(n) ?? 0;
			let list = byLayer.get(layer);
			if (!list) byLayer.set(layer, (list = []));
			list.push(n);
		}
		const rows = Math.max(1, ...[...byLayer.values()].map((l) => l.length));
		const nodes: { name: string; x: number; y: number; state: string }[] = [];
		for (const [layer, list] of [...byLayer.entries()].sort((a, b) => a[0] - b[0])) {
			list.sort((a, b) => a.localeCompare(b));
			list.forEach((name, i) => {
				nodes.push({
					name,
					x: 90 + layer * 230,
					y: 60 + i * 90 + ((rows - list.length) * 90) / 2,
					state: stateByName.get(name) ?? flat.state.get(name) ?? 'Unknown'
				});
			});
		}
		const edges = [...new Map(flat.links.map((l) => [l.from + '->' + l.to, l])).values()];
		return { nodes, edges, layers: byLayer.size, rows };
	});

	const nodes = $derived(layout.nodes);
	const edges = $derived(layout.edges);
	const nodeByName = $derived(new Map(nodes.map((n) => [n.name, n])));

	function fill(state: string): string {
		if (state === 'Running' || state === 'Ready') return 'oklch(0.6 0.15 150)';
		if (state === 'Failed' || state === 'Error') return 'oklch(0.55 0.2 25)';
		if (state === 'Pending') return 'oklch(0.7 0.15 80)';
		return 'oklch(0.55 0.01 260)';
	}

	function short(name: string): string {
		return name.length > 17 ? name.slice(0, 16) + '…' : name;
	}
</script>

<div class="card p-4">
	<h2 class="text-sm font-semibold">
		Dependency graph <span class="font-normal text-muted-foreground">
			({graphInstance}, read-only in v1)
		</span>
	</h2>
	{#if $graph.isPending}
		<p class="mt-4 text-sm text-muted-foreground">Loading graph…</p>
	{:else if $graph.isError}
		<p class="mt-4 text-sm text-destructive">Could not load the graph from process-compose.</p>
	{:else if !nodes.length}
		<p class="mt-4 text-sm text-muted-foreground">No processes to draw yet.</p>
	{:else}
		<svg
			viewBox="0 0 {Math.max(400, 180 + (layout.layers - 1) * 230)} {Math.max(
				220,
				120 + layout.rows * 90
			)}"
			class="mt-2 w-full"
			role="img"
			aria-label="Process dependency graph"
		>
			{#each edges as e (e.from + '->' + e.to)}
				{@const a = nodeByName.get(e.from)}
				{@const b = nodeByName.get(e.to)}
				{#if a && b}
					{@const forward = b.x > a.x}
					<line
						x1={forward ? a.x + 70 : a.x}
						y1={a.y}
						x2={forward ? b.x - 70 : b.x}
						y2={b.y}
						stroke="var(--border)"
						stroke-width="1.5"
						marker-end="url(#arrow)"
					>
						<title>{e.to} depends on {e.from}</title>
					</line>
				{/if}
			{/each}
			<defs>
				<marker id="arrow" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto">
					<path d="M0,0 L0,6 L8,3 z" fill="var(--border)" />
				</marker>
			</defs>
			{#each nodes as n (n.name)}
				<g
					class="cursor-pointer"
					role="button"
					tabindex="0"
					onclick={() => onOpen(n.name)}
					onkeydown={(e) => {
						if (e.key === 'Enter' || e.key === ' ') onOpen(n.name);
					}}
				>
					<title>{n.name} ({n.state})</title>
					<rect
						x={n.x - 70}
						y={n.y - 28}
						width="140"
						height="56"
						rx="12"
						fill={fill(n.state)}
						fill-opacity="0.15"
						stroke={fill(n.state)}
						stroke-width="1.5"
					/>
					<circle cx={n.x - 52} cy={n.y} r="5" fill={fill(n.state)} />
					<text
						x={n.x - 40}
						y={n.y - 2}
						fill="var(--foreground)"
						font-size="13"
						font-family="monospace"
					>
						{short(n.name)}
					</text>
					<text x={n.x - 40} y={n.y + 16} fill="var(--muted-foreground)" font-size="11">
						{n.state}
					</text>
				</g>
			{/each}
		</svg>
		<p class="mt-2 text-xs text-muted-foreground">
			Click a node to open its details. Arrows point from a dependency to the process that needs it;
			columns are dependency depth.
		</p>
	{/if}
</div>
