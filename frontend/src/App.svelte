<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { ModeWatcher, toggleMode } from 'mode-watcher';
	import { Bell, Moon, Sun, Search, Square, LayoutGrid, Share2 } from 'lucide-svelte';
	import {
		clusterQuery,
		instancesQuery,
		versionQuery,
		uiQuery,
		projectQuery,
		historyQuery,
		connectStatesWS,
		stopAllMutation,
		keys
	} from './lib/api';
	import Processes from './routes/Processes.svelte';
	import Graph from './routes/Graph.svelte';
	import ProcessDrawer from './lib/components/ProcessDrawer.svelte';
	import ConfirmDialog from './lib/components/ConfirmDialog.svelte';
	import Toasts, { toast } from './lib/components/Toasts.svelte';
	import { registerWebMCP } from './lib/webmcp';
	import { uiParams, syncUrl, loadUrl, openProcess, closeProcess } from './lib/urlState.svelte';

	const queryClient = useQueryClient();

	let view: 'processes' | 'graph' = $state(location.pathname === '/graph' ? 'graph' : 'processes');
	// Everything shareable lives in the query string (lib/urlState.svelte.ts).
	const drawerName = $derived(uiParams.process || null);
	const drawerInstance = $derived(uiParams.pi || 'default');
	let searchInput: HTMLInputElement | null = $state(null);
	let stopTarget: string | null = $state(null);
	let stopTargetInstance: string = $state('default');
	let stopConfirmOpen = $state(false);
	let stopAllOpen = $state(false);
	let wsLive = $state(false);
	let pollTimer: ReturnType<typeof setInterval> | null = null;

	$effect(() => syncUrl());

	const cluster = clusterQuery();
	const instances = instancesQuery();
	const version = versionQuery();
	const ui = uiQuery();
	const appTitle = $derived($ui.data?.title || 'process-compose-webui');
	const footerNote = $derived($ui.data?.footer_note || '');
	$effect(() => {
		document.title = appTitle;
	});
	const project = $derived(
		projectQuery(uiParams.instance === 'all' ? 'default' : uiParams.instance)
	);
	const allHistory = $derived(
		historyQuery(undefined, 100, uiParams.instance === 'all' ? 'default' : uiParams.instance)
	);
	const stopAll = $derived(
		stopAllMutation(uiParams.instance === 'all' ? 'default' : uiParams.instance)
	);

	function selectInstance(id: string) {
		uiParams.instance = id;
	}

	const counts = $derived.by(() => {
		const c = $cluster.data;
		if (!c) return { running: 0, stopped: 0, failed: 0 };
		if (uiParams.instance === 'all')
			return { running: c.running, stopped: c.stopped, failed: c.failed };
		const inst = c.instances.find((i) => i.id === uiParams.instance);
		return inst
			? { running: inst.running, stopped: inst.stopped, failed: inst.failed }
			: { running: 0, stopped: 0, failed: 0 };
	});

	const unreadAlerts = $derived.by(() => {
		const h = $allHistory.data ?? [];
		return h.filter((e) => e.to === 'Failed' || e.to === 'Error').length;
	});

	const projectName = $derived.by(() => {
		const d = $project.data;
		if (!d) return 'default';
		const n = d.name ?? d.project_name ?? d.project;
		return typeof n === 'string' && n ? n : 'default';
	});

	function navigate(v: 'processes' | 'graph') {
		view = v;
		const u = new URL(location.href);
		u.pathname = v === 'graph' ? '/graph' : '/';
		history.pushState({}, '', u);
	}

	function openDrawer(name: string, instanceId?: string) {
		openProcess(name, instanceId ?? (uiParams.instance === 'all' ? 'default' : uiParams.instance));
	}

	onMount(() => {
		registerWebMCP();
		if (location.pathname === '/graph') view = 'graph';
		const onKey = (e: KeyboardEvent) => {
			if (e.key === '/' && document.activeElement?.tagName !== 'INPUT') {
				e.preventDefault();
				searchInput?.focus();
			}
		};
		window.addEventListener('keydown', onKey);
		const onPop = () => {
			loadUrl();
			view = location.pathname === '/graph' ? 'graph' : 'processes';
		};
		window.addEventListener('popstate', onPop);

		let disconnect: (() => void) | null = null;
		let wsTimer: ReturnType<typeof setTimeout> | null = null;
		const connect = () => {
			disconnect?.();
			disconnect = connectStatesWS(
				() => {
					wsLive = true;
					void queryClient.invalidateQueries({ queryKey: keys.cluster });
					void queryClient.invalidateQueries({ queryKey: keys.history() });
					if (pollTimer) {
						clearInterval(pollTimer);
						pollTimer = null;
					}
				},
				uiParams.instance === 'all' ? 'default' : uiParams.instance
			);
			// If no WS event arrives, assume WS is down and poll every 2s.
			wsTimer = setTimeout(() => {
				if (!wsLive && !pollTimer) {
					pollTimer = setInterval(() => {
						void queryClient.invalidateQueries({ queryKey: keys.cluster });
					}, 2000);
				}
			}, 3000);
		};
		connect();

		return () => {
			window.removeEventListener('keydown', onKey);
			window.removeEventListener('popstate', onPop);
			disconnect?.();
			if (wsTimer) clearTimeout(wsTimer);
			if (pollTimer) clearInterval(pollTimer);
		};
	});
	onDestroy(() => {
		if (pollTimer) clearInterval(pollTimer);
	});

	function doStopAll() {
		$stopAll.mutate(undefined, {
			onSuccess: () => toast('success', 'Stop-all requested'),
			onError: (e) => toast('error', `Stop-all failed: ${e.message}`)
		});
	}
</script>

<ModeWatcher />
<div class="mx-auto flex min-h-screen w-full max-w-5xl flex-col px-3 sm:px-4">
	<header
		class="sticky top-0 z-40 -mx-3 border-b border-border bg-background/80 px-3 py-3 backdrop-blur-xl sm:-mx-4 sm:px-4"
	>
		<div class="flex flex-wrap items-center gap-2">
			<img src="/favicon.svg" alt="process-compose-webui logo" class="h-7 w-7 rounded-lg" />
			<h1 class="text-base font-bold tracking-tight">{appTitle}</h1>
			<span class="rounded-full border border-border px-2 py-0.5 text-xs text-muted-foreground">
				{projectName}
			</span>
			<span class="hidden text-xs text-muted-foreground sm:inline">
				{counts.running} running · {counts.stopped} stopped · {counts.failed} failed
			</span>
			{#if ($instances.data ?? []).length > 1}
				<select
					bind:value={uiParams.instance}
					onchange={(e) => selectInstance((e.target as HTMLSelectElement).value)}
					class="rounded-xl border border-border bg-card px-2 py-1.5 text-sm"
					aria-label="Select instance"
				>
					<option value="all">All instances</option>
					{#each $instances.data ?? [] as inst (inst.id)}
						<option value={inst.id}>{inst.label}</option>
					{/each}
				</select>
			{/if}
			<span
				class="ml-auto flex items-center gap-1.5 text-xs text-muted-foreground"
				title={wsLive ? 'Live via WebSocket' : 'Polling every 2s'}
			>
				<span class="h-2 w-2 rounded-full {wsLive ? 'bg-emerald-500' : 'bg-amber-500'}"></span>
				{wsLive ? 'Live' : 'Polling'}
			</span>
			<div class="relative">
				<Search
					class="pointer-events-none absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
				/>
				<input
					bind:this={searchInput}
					bind:value={uiParams.q}
					type="search"
					placeholder="Search…  ( / )"
					aria-label="Search processes"
					class="w-40 rounded-xl border border-border bg-card py-1.5 pl-8 pr-2 text-sm outline-none focus:border-primary sm:w-56"
				/>
			</div>
			<button
				class="relative rounded-xl border border-border p-2 hover:bg-muted"
				aria-label="Alerts"
				title="Crash / health alerts"
				onclick={() => (uiParams.alerts = !uiParams.alerts)}
			>
				<Bell class="h-4 w-4" />
				{#if unreadAlerts > 0}
					<span
						class="absolute -right-1 -top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-bold text-white"
					>
						{unreadAlerts}
					</span>
				{/if}
			</button>
			<button
				class="rounded-xl border border-border p-2 hover:bg-muted"
				aria-label="Toggle dark / light mode"
				onclick={toggleMode}
			>
				<Moon class="h-4 w-4 dark:hidden" />
				<Sun class="hidden h-4 w-4 dark:block" />
			</button>
		</div>
		<nav class="mt-2 flex items-center gap-1" aria-label="Views">
			<button
				class="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm {view === 'processes'
					? 'bg-muted font-medium'
					: 'text-muted-foreground'}"
				onclick={() => navigate('processes')}
			>
				<LayoutGrid class="h-4 w-4" /> Processes
			</button>
			<button
				class="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm {view === 'graph'
					? 'bg-muted font-medium'
					: 'text-muted-foreground'}"
				onclick={() => navigate('graph')}
			>
				<Share2 class="h-4 w-4" /> Graph
			</button>
			<button
				class="ml-auto flex items-center gap-1.5 rounded-xl bg-destructive px-3 py-1.5 text-sm font-medium text-white hover:opacity-90"
				onclick={() => (stopAllOpen = true)}
			>
				<Square class="h-4 w-4" /> Stop all
			</button>
		</nav>
	</header>

	{#if uiParams.alerts}
		<section class="card mt-3 max-h-72 overflow-auto p-4" aria-label="Recent alerts">
			<div class="mb-2 flex items-center justify-between">
				<h2 class="text-sm font-semibold">Recent crashes &amp; health failures</h2>
				<button
					class="text-xs text-muted-foreground hover:text-foreground"
					onclick={() => (uiParams.alerts = false)}
				>
					Close
				</button>
			</div>
			{#if $allHistory.isPending}
				<p class="text-sm text-muted-foreground">Loading…</p>
			{:else if !($allHistory.data ?? []).length}
				<p class="text-sm text-muted-foreground">No history recorded yet.</p>
			{:else}
				<ul class="space-y-2 text-sm">
					{#each ($allHistory.data ?? []).slice(0, 20) as e (e.ts + e.name + e.to)}
						<li class="flex flex-wrap items-baseline gap-x-2">
							<span class="font-mono font-medium">{e.name}</span>
							<span>{e.from || '—'} → {e.to}</span>
							<span class="text-xs text-muted-foreground">{new Date(e.ts).toLocaleString()}</span>
							{#if e.stderr_tail}<span
									class="w-full truncate font-mono text-xs text-red-600 dark:text-red-400"
								>
									{e.stderr_tail}
								</span>{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	{/if}

	<main class="flex-1 py-4">
		<svelte:boundary
			onerror={(e) => {
				console.error(e);
				toast('error', 'Something went wrong in this view — try reloading.');
			}}
		>
			{#if view === 'processes'}
				<Processes
					search={uiParams.q}
					instanceId={uiParams.instance}
					onOpen={openDrawer}
					onStopRequest={(n, iid) => {
						stopTarget = n;
						stopTargetInstance = iid;
						stopConfirmOpen = true;
					}}
				/>
			{:else}
				<Graph instanceId={uiParams.instance} onOpen={openDrawer} />
			{/if}
			{#snippet failed()}
				<div class="card p-8 text-center text-sm">
					<p class="font-medium">This view failed to render.</p>
					<p class="mt-1 text-muted-foreground">
						Reload the page; the backend and your processes are unaffected.
					</p>
				</div>
			{/snippet}
		</svelte:boundary>
	</main>

	<footer class="pb-4 text-center text-xs text-muted-foreground">
		{#if $version.data}
			<a class="underline" href={$version.data.release_url} target="_blank" rel="noreferrer">
				process-compose-webui {$version.data.version}
			</a>
		{:else}
			process-compose-webui
		{/if}
		· process-compose {$project.data ? 'connected' : '—'}{footerNote ? ` · ${footerNote}` : ''}
	</footer>
</div>

{#if drawerName}
	<ProcessDrawer name={drawerName} instanceId={drawerInstance} onClose={closeProcess} />
{/if}

<ConfirmDialog
	bind:open={stopAllOpen}
	title="Stop all processes?"
	description="This stops every process in the project, including this UI if managed by process-compose."
	confirmLabel="Stop all"
	onConfirm={doStopAll}
/>
{#if stopTarget}
	<ConfirmDialog
		bind:open={stopConfirmOpen}
		title="Stop {stopTarget}?"
		description="The process will stop. With restart: always it may be restarted by process-compose — use Disable in process-compose to keep it down."
		confirmLabel="Stop"
		onConfirm={() => {
			if (!stopTarget) return;
			const n: string = stopTarget;
			stopTarget = null;
			// Reuse the table mutation path via a direct call:
			const stopBase =
				stopTargetInstance === 'default'
					? '/api'
					: `/api/instances/${encodeURIComponent(stopTargetInstance)}`;
			fetch(`${stopBase}/process/${encodeURIComponent(n)}/stop`, { method: 'PATCH' })
				.then(() => {
					void queryClient.invalidateQueries({ queryKey: keys.cluster });
					toast('success', `Stop requested for ${n}`);
				})
				.catch((e) => toast('error', `Stop ${n} failed: ${e instanceof Error ? e.message : e}`));
		}}
	/>
{/if}
<Toasts />
