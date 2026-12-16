<script lang="ts">
	import { graphQuery } from '../api';
	import type { ProcessInfo } from '../types';

	let { states, onOpen }: { states: ProcessInfo[]; onOpen: (name: string) => void } = $props();

	const graph = graphQuery();

	type RawNode = Record<string, any>;
	type Flat = {
		names: string[];
		links: { from: string; to: string }[];
		state: Map<string, string>;
	};

	// process-compose returns nodes either as an array or as a nested map of
	// { name: { process_status, depends_on: { dep: { ... } } } }.
	function flatten(g: Record<string, any> | undefined): Flat {
		const out: Flat = { names: [], links: [], state: new Map() };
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
	const stateByName = $derived(new Map(states.map((p) => [p.name, p.state ?? 'Unknown'])));

	const nodes = $derived.by(() => {
		const g = $graph.data as Record<string, any> | undefined;
		let names = flat.names;
		if (Array.isArray(g?.nodes)) names = g.nodes.map((n) => (typeof n === 'string' ? n : n.name));
		if (!names.length) names = states.map((p) => p.name);
		const cols = Math.max(1, Math.ceil(Math.sqrt(names.length)));
		return names.map((name, i) => ({
			name,
			x: 90 + (i % cols) * 220,
			y: 60 + Math.floor(i / cols) * 110,
			state: stateByName.get(name) ?? flat.state.get(name) ?? 'Unknown'
		}));
	});

	const edges = $derived.by(() => {
		const g = $graph.data as Record<string, any> | undefined;
		if (Array.isArray(g?.edges)) {
			return g.edges
				.filter((e) => typeof e === 'object' && e.from && e.to)
				.map((e) => ({ from: String(e.from), to: String(e.to) }));
		}
		return flat.links;
	});

	const nodeByName = $derived(new Map(nodes.map((n) => [n.name, n])));

	function fill(state: string): string {
		if (state === 'Running' || state === 'Ready') return 'oklch(0.6 0.15 150)';
		if (state === 'Failed' || state === 'Error') return 'oklch(0.55 0.2 25)';
		if (state === 'Pending') return 'oklch(0.7 0.15 80)';
		return 'oklch(0.55 0.01 260)';
	}
</script>

<div class="card p-4">
	<h2 class="text-sm font-semibold">
		Dependency graph <span class="font-normal text-muted-foreground">(read-only in v1)</span>
	</h2>
	{#if $graph.isPending}
		<p class="mt-4 text-sm text-muted-foreground">Loading graph…</p>
	{:else if $graph.isError}
		<p class="mt-4 text-sm text-destructive">Could not load the graph from process-compose.</p>
	{:else if !nodes.length}
		<p class="mt-4 text-sm text-muted-foreground">No processes to draw yet.</p>
	{:else}
		<svg
			viewBox="0 0 {Math.max(400, Math.ceil(Math.sqrt(nodes.length)) * 220 + 40)} {Math.max(
				220,
				Math.ceil(nodes.length / Math.max(1, Math.ceil(Math.sqrt(nodes.length)))) * 110 + 40
			)}"
			class="mt-2 w-full"
			role="img"
			aria-label="Process dependency graph"
		>
			{#each edges as e (e.from + '->' + e.to)}
				{@const a = nodeByName.get(e.from)}
				{@const b = nodeByName.get(e.to)}
				{#if a && b}
					<line
						x1={a.x + 70}
						y1={a.y}
						x2={b.x - 70}
						y2={b.y}
						stroke="var(--border)"
						stroke-width="1.5"
						marker-end="url(#arrow)"
					/>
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
						{n.name}
					</text>
					<text x={n.x - 40} y={n.y + 16} fill="var(--muted-foreground)" font-size="11">
						{n.state}
					</text>
				</g>
			{/each}
		</svg>
		<p class="mt-2 text-xs text-muted-foreground">
			Click a node to open its details. Edges show depends_on relationships.
		</p>
	{/if}
</div>
