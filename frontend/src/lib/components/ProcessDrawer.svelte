<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { Tabs } from 'bits-ui';
	import { X, Maximize2, Minimize2, Download, Trash2, ArrowDownToLine } from 'lucide-svelte';
	import {
		processQuery,
		historyQuery,
		fetchLogs,
		clearLogs,
		connectLogsWS,
		formatUptime,
		maskEnvValue
	} from '../api';
	import { ansiToHtml, tryParseJson } from '../ansi';
	import StatePill from './StatePill.svelte';
	import { toast } from './Toasts.svelte';
	import { uiParams } from '../urlState.svelte';

	let {
		name,
		onClose,
		instanceId = 'default'
	}: { name: string; onClose: () => void; instanceId?: string } = $props();

	const detail = $derived(processQuery(name, instanceId));
	const history = $derived(historyQuery(name, 100, instanceId));

	// --- drawer sizing ---
	let width = $state(560);
	let fullscreen = $state(false);
	let dragging = $state(false);

	function onDragMove(e: PointerEvent) {
		if (!dragging) return;
		width = Math.min(Math.max(window.innerWidth - e.clientX, 320), 900);
	}

	onMount(() => {
		if (window.innerWidth < 768) width = window.innerWidth;
		const key = (e: KeyboardEvent) => {
			if (e.key === 'Escape') onClose();
		};
		window.addEventListener('keydown', key);
		window.addEventListener('pointermove', onDragMove);
		window.addEventListener('pointerup', () => (dragging = false));
		return () => {
			window.removeEventListener('keydown', key);
			window.removeEventListener('pointermove', onDragMove);
		};
	});

	// --- logs ---
	let lines = $state<string[]>([]);
	// Drawer controls are shareable: read from the URL, write back on change.
	let follow = $state(uiParams.follow);
	let wrap = $state(uiParams.wrap);
	let filter = $state(uiParams.lf);
	let stream: 'all' | 'stdout' | 'stderr' = $state(uiParams.stream);
	$effect(() => {
		uiParams.follow = follow;
		uiParams.wrap = wrap;
		uiParams.lf = filter;
		uiParams.stream = stream;
	});
	let prettyJson: string | null = $state(null);
	let logBox: HTMLDivElement | null = $state(null);
	let wsConnected = $state(false);
	let disconnect: (() => void) | null = null;
	let offset = 0;

	const filtered = $derived(
		lines.filter((l) => {
			if (filter && !l.toLowerCase().includes(filter.toLowerCase())) return false;
			if (stream === 'stderr') return /stderr|\[err\]/i.test(l);
			if (stream === 'stdout') return !/stderr|\[err\]/i.test(l);
			return true;
		})
	);

	function scrollBottom() {
		if (follow && logBox) logBox.scrollTop = logBox.scrollHeight;
	}

	async function loadInitial() {
		try {
			lines = await fetchLogs(name, 0, 100, instanceId);
			offset = lines.length;
			setTimeout(scrollBottom, 0);
		} catch (e) {
			toast('error', `Could not load logs: ${e instanceof Error ? e.message : e}`);
		}
	}

	function startWS() {
		disconnect?.();
		disconnect = connectLogsWS(
			name,
			(line) => {
				lines = [...lines.slice(-999), line];
				offset += 1;
				wsConnected = true;
				setTimeout(scrollBottom, 0);
			},
			() => {
				wsConnected = false;
			},
			instanceId
		);
	}

	onMount(() => {
		void loadInitial();
		startWS();
	});
	onDestroy(() => disconnect?.());

	async function download() {
		const blob = new Blob([lines.join('\n')], { type: 'text/plain' });
		const a = document.createElement('a');
		a.href = URL.createObjectURL(blob);
		a.download = `${name}.log`;
		a.click();
		URL.revokeObjectURL(a.href);
	}

	async function clear() {
		try {
			await clearLogs(name, instanceId);
			lines = [];
			toast('success', `Logs cleared for ${name}`);
		} catch (e) {
			toast('error', `Could not clear logs: ${e instanceof Error ? e.message : e}`);
		}
	}

	const p = $derived($detail.data);
	const envEntries = $derived.by(() => {
		if (!p?.environment) return [] as [string, string][];
		if (Array.isArray(p.environment)) {
			return p.environment.map((e) => {
				const i = e.indexOf('=');
				return i >= 0 ? [e.slice(0, i), e.slice(i + 1)] : [e, ''];
			}) as [string, string][];
		}
		return Object.entries(p.environment) as [string, string][];
	});

	function historyIcon(to: string): string {
		if (to === 'Failed' || to === 'Error') return 'bg-red-500';
		if (to === 'Running') return 'bg-emerald-500';
		if (to === 'Stopped') return 'bg-zinc-400';
		return 'bg-amber-500';
	}
</script>

<div
	class="fixed inset-y-0 right-0 z-50 flex flex-col border-l border-border bg-card shadow-2xl backdrop-blur-xl"
	style="width: {fullscreen ? '100vw' : `${width}px`}; max-width: 100vw;"
	role="dialog"
	aria-label="Process details for {name}"
>
	<div
		class="w-1.5 cursor-ew-resize touch-none self-stretch bg-transparent hover:bg-primary/30"
		role="separator"
		aria-label="Resize drawer"
		onpointerdown={() => (dragging = true)}
	></div>
	<div class="flex items-center gap-2 border-b border-border px-4 py-3">
		<div class="min-w-0 flex-1">
			<div class="truncate font-mono text-sm font-semibold">{name}</div>
			<div class="flex items-center gap-2 text-xs text-muted-foreground">
				{#if p}
					<StatePill state={p.state} />
					{#if p.pid}<span>PID {p.pid}</span>{/if}
					<span>{formatUptime(p.uptime)} uptime</span>
				{/if}
			</div>
		</div>
		<button
			class="rounded-lg p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
			aria-label={fullscreen ? 'Exit fullscreen' : 'Fullscreen'}
			onclick={() => (fullscreen = !fullscreen)}
		>
			{#if fullscreen}<Minimize2 class="h-4 w-4" />{:else}<Maximize2 class="h-4 w-4" />{/if}
		</button>
		<button
			class="rounded-lg p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
			aria-label="Close"
			onclick={onClose}
		>
			<X class="h-5 w-5" />
		</button>
	</div>

	<Tabs.Root
		value={uiParams.tab}
		onValueChange={(v) => (uiParams.tab = v as typeof uiParams.tab)}
		class="flex min-h-0 flex-1 flex-col"
	>
		<Tabs.List class="flex gap-1 border-b border-border px-3 pt-2">
			<Tabs.Trigger
				value="logs"
				class="rounded-t-lg px-3 py-2 text-sm font-medium text-muted-foreground data-[state=active]:bg-muted data-[state=active]:text-foreground"
			>
				Logs {#if wsConnected}<span
						class="ml-1 inline-block h-1.5 w-1.5 rounded-full bg-emerald-500 align-middle"
					></span>{/if}
			</Tabs.Trigger>
			<Tabs.Trigger
				value="details"
				class="rounded-t-lg px-3 py-2 text-sm font-medium text-muted-foreground data-[state=active]:bg-muted data-[state=active]:text-foreground"
			>
				Details
			</Tabs.Trigger>
			<Tabs.Trigger
				value="history"
				class="rounded-t-lg px-3 py-2 text-sm font-medium text-muted-foreground data-[state=active]:bg-muted data-[state=active]:text-foreground"
			>
				History
			</Tabs.Trigger>
		</Tabs.List>

		<Tabs.Content value="logs" class="flex min-h-0 flex-1 flex-col">
			<div class="flex flex-wrap items-center gap-2 border-b border-border px-3 py-2 text-xs">
				<label class="flex items-center gap-1">
					<input type="checkbox" bind:checked={follow} /> Follow
				</label>
				<label class="flex items-center gap-1">
					<input type="checkbox" bind:checked={wrap} /> Wrap
				</label>
				<select
					bind:value={stream}
					class="rounded-lg border border-border bg-card px-1.5 py-1"
					aria-label="Stream filter"
				>
					<option value="all">stdout + stderr</option>
					<option value="stdout">stdout</option>
					<option value="stderr">stderr</option>
				</select>
				<input
					type="search"
					placeholder="Filter logs…"
					bind:value={filter}
					class="min-w-0 flex-1 rounded-lg border border-border bg-background px-2 py-1"
					aria-label="Filter logs"
				/>
				<button
					class="rounded-lg p-1.5 hover:bg-muted"
					aria-label="Download logs"
					onclick={download}
				>
					<Download class="h-4 w-4" />
				</button>
				<button class="rounded-lg p-1.5 hover:bg-muted" aria-label="Clear logs" onclick={clear}>
					<Trash2 class="h-4 w-4" />
				</button>
				<button
					class="rounded-lg p-1.5 hover:bg-muted"
					aria-label="Scroll to bottom"
					onclick={scrollBottom}
				>
					<ArrowDownToLine class="h-4 w-4" />
				</button>
			</div>
			<div
				bind:this={logBox}
				class="scrollbar-thin min-h-0 flex-1 overflow-auto bg-black/80 p-3 font-mono text-xs leading-5 text-zinc-200 dark:bg-black/60"
			>
				{#if filtered.length === 0}
					<p class="text-zinc-500">No log lines yet.</p>
				{:else}
					{#each filtered as line, i (i)}
						{@const parsed = tryParseJson(line)}
						{#if parsed}
							<button
								type="button"
								class="block w-full cursor-pointer text-left hover:bg-white/5 {wrap
									? 'whitespace-pre-wrap break-words'
									: 'whitespace-pre'}"
								onclick={() => (prettyJson = JSON.stringify(parsed, null, 2))}
							>
								{@html ansiToHtml(line)}
							</button>
						{:else}
							<div class={wrap ? 'whitespace-pre-wrap break-words' : 'whitespace-pre'}>
								{@html ansiToHtml(line)}
							</div>
						{/if}
					{/each}
				{/if}
			</div>
			{#if prettyJson}
				<div class="border-t border-border bg-muted/50 p-3">
					<div class="mb-1 flex items-center justify-between text-xs font-medium">
						<span>JSON line</span>
						<button
							class="rounded p-1 hover:bg-muted"
							aria-label="Close JSON view"
							onclick={() => (prettyJson = null)}
						>
							<X class="h-4 w-4" />
						</button>
					</div>
					<pre
						class="scrollbar-thin max-h-48 overflow-auto whitespace-pre-wrap break-words font-mono text-xs">{prettyJson}</pre>
				</div>
			{/if}
		</Tabs.Content>

		<Tabs.Content value="details" class="scrollbar-thin min-h-0 flex-1 overflow-auto p-4 text-sm">
			{#if $detail.isPending}
				<p class="text-muted-foreground">Loading…</p>
			{:else if $detail.isError}
				<p class="text-destructive">Could not load details.</p>
			{:else if p}
				<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
					<dt class="text-muted-foreground">Command</dt>
					<dd class="break-all font-mono text-xs">{p.command ?? '—'}</dd>
					<dt class="text-muted-foreground">Working dir</dt>
					<dd class="break-all font-mono text-xs">{p.working_dir ?? '—'}</dd>
					<dt class="text-muted-foreground">PID</dt>
					<dd>{p.pid ?? '—'}</dd>
					<dt class="text-muted-foreground">Uptime</dt>
					<dd>{formatUptime(p.uptime)}</dd>
					<dt class="text-muted-foreground">Restarts</dt>
					<dd>{p.restarts ?? '—'}</dd>
					<dt class="text-muted-foreground">Restart policy</dt>
					<dd>{p.restart ?? '—'}</dd>
					<dt class="text-muted-foreground">Ports</dt>
					<dd>{Array.isArray(p.ports) ? p.ports.join(', ') : (p.ports ?? '—')}</dd>
					<dt class="text-muted-foreground">Health</dt>
					<dd>{p.health ?? '—'}</dd>
					{#if p.cpu !== undefined}
						<dt class="text-muted-foreground">CPU</dt>
						<dd>{p.cpu}%</dd>
					{/if}
					{#if p.mem !== undefined}
						<dt class="text-muted-foreground">Memory</dt>
						<dd>{p.mem}</dd>
					{/if}
					<dt class="text-muted-foreground">Depends on</dt>
					<dd>
						{#if p.depends_on}
							{#each Object.entries(p.depends_on) as [dep, cond]}
								<div class="font-mono text-xs">{dep} — {cond?.condition ?? ''}</div>
							{/each}
						{:else}—{/if}
					</dd>
					<dt class="text-muted-foreground">Readiness probe</dt>
					<dd class="break-all font-mono text-xs">
						{p.readiness_probe ? JSON.stringify(p.readiness_probe) : '—'}
					</dd>
				</dl>
				{#if envEntries.length}
					<h3 class="mb-2 mt-5 font-medium">
						Environment <span class="text-xs text-muted-foreground">(secrets masked)</span>
					</h3>
					<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 font-mono text-xs">
						{#each envEntries as [k, v]}
							<dt class="text-muted-foreground">{k}</dt>
							<dd class="break-all">{maskEnvValue(k, v)}</dd>
						{/each}
					</dl>
				{/if}
			{/if}
		</Tabs.Content>

		<Tabs.Content value="history" class="scrollbar-thin min-h-0 flex-1 overflow-auto p-4">
			{#if $history.isPending}
				<p class="text-sm text-muted-foreground">Loading…</p>
			{:else if $history.isError}
				<p class="text-sm text-destructive">Could not load history.</p>
			{:else if !$history.data?.length}
				<p class="text-sm text-muted-foreground">
					No state transitions recorded yet. History starts when this UI is running and a process
					changes state.
				</p>
			{:else}
				<ol class="relative space-y-3 border-l border-border pl-4">
					{#each $history.data as e (e.ts + e.name + e.to)}
						<li class="relative text-sm">
							<span class="absolute -left-[21px] top-1 h-2.5 w-2.5 rounded-full {historyIcon(e.to)}"
							></span>
							<div class="flex flex-wrap items-baseline gap-x-2">
								<span class="font-medium">{e.from || '—'} → {e.to}</span>
								<span class="text-xs text-muted-foreground">{new Date(e.ts).toLocaleString()}</span>
								{#if e.pid}<span class="text-xs text-muted-foreground">PID {e.pid}</span>{/if}
							</div>
							{#if e.stderr_tail}
								<pre
									class="mt-1 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-red-500/10 p-2 font-mono text-xs text-red-600 dark:text-red-400">{e.stderr_tail}</pre>
							{/if}
						</li>
					{/each}
				</ol>
			{/if}
		</Tabs.Content>
	</Tabs.Root>
</div>
