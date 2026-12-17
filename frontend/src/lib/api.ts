// All server state goes through TanStack Query. The frontend never sees
// the process-compose token — every call goes to the Go BFF on same origin.
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import type {
	Cluster,
	Graph,
	HistoryEntry,
	Instance,
	ProcessInfo,
	UIConfig,
	VersionInfo
} from './types';

async function req<T>(path: string, init?: RequestInit): Promise<T> {
	const res = await fetch(path, init);
	if (!res.ok) {
		const text = await res.text().catch(() => '');
		throw new Error(text || `Request failed: ${res.status}`);
	}
	if (res.status === 204) return undefined as T;
	return (await res.json()) as T;
}

export const keys = {
	instances: ['instances'] as const,
	cluster: ['cluster'] as const,
	version: ['version'] as const,
	ui: ['ui'] as const,
	processes: (instanceId = 'default') => ['processes', instanceId] as const,
	process: (name: string, instanceId = 'default') => ['process', instanceId, name] as const,
	ports: (instanceId = 'default') => ['ports', instanceId] as const,
	logs: (name: string, instanceId = 'default') => ['logs', instanceId, name] as const,
	history: (name?: string, instanceId = 'default') =>
		['history', instanceId, name ?? 'all'] as const,
	graph: (instanceId = 'default') => ['graph', instanceId] as const,
	project: (instanceId = 'default') => ['project', instanceId] as const
};

export function instancesQuery() {
	return createQuery({
		queryKey: keys.instances,
		queryFn: () => req<Instance[]>('/api/instances'),
		staleTime: 10000
	});
}

export function clusterQuery() {
	return createQuery({
		queryKey: keys.cluster,
		queryFn: () => req<Cluster>('/api/cluster'),
		staleTime: 2000
	});
}

export function versionQuery() {
	return createQuery({
		queryKey: keys.version,
		queryFn: () => req<VersionInfo>('/api/version'),
		staleTime: 60000
	});
}

export function uiQuery() {
	return createQuery({
		queryKey: keys.ui,
		queryFn: () => req<UIConfig>('/api/ui'),
		staleTime: 60000
	});
}

export function instanceProcessesQuery(instanceId: string) {
	return createQuery({
		queryKey: keys.processes(instanceId),
		queryFn: () =>
			req<ProcessInfo[] | Record<string, ProcessInfo>>(
				`/api/instances/${encodeURIComponent(instanceId)}/processes`
			),
		staleTime: 2000,
		enabled: !!instanceId
	});
}

export function processesQuery() {
	return createQuery({
		queryKey: keys.processes('default'),
		queryFn: () => req<ProcessInfo[] | Record<string, ProcessInfo>>('/api/processes'),
		staleTime: 2000
	});
}

export function processQuery(name: string, instanceId = 'default') {
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createQuery({
		queryKey: keys.process(name, instanceId),
		queryFn: () => req<ProcessInfo>(`${base}/process/${encodeURIComponent(name)}`),
		staleTime: 2000,
		enabled: !!name
	});
}

// Ports for every process of an instance in one call (the BFF fans out and caches).
export function portsMapQuery(instanceId = 'default') {
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createQuery({
		queryKey: keys.ports(instanceId),
		queryFn: () => req<Record<string, number[]>>(`${base}/processes/ports`),
		staleTime: 30000
	});
}

export function graphQuery(instanceId = 'default') {
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createQuery({
		queryKey: keys.graph(instanceId),
		queryFn: () => req<Graph>(`${base}/graph`),
		staleTime: 5000
	});
}

export function projectQuery(instanceId = 'default') {
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createQuery({
		queryKey: keys.project(instanceId),
		queryFn: () => req<Record<string, unknown>>(`${base}/project`),
		staleTime: 5000
	});
}

export function historyQuery(name?: string, limit = 100, instanceId = 'default') {
	const q = name ? `?name=${encodeURIComponent(name)}&limit=${limit}` : `?limit=${limit}`;
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createQuery({
		queryKey: keys.history(name, instanceId),
		queryFn: () => req<HistoryEntry[]>(`${base}/history${q}`),
		staleTime: 5000
	});
}

export async function fetchLogs(
	name: string,
	endOffset = 0,
	limit = 100,
	instanceId = 'default'
): Promise<string[]> {
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	const data = await req<unknown>(
		`${base}/process/${encodeURIComponent(name)}/logs?endOffset=${endOffset}&limit=${limit}`
	);
	// Upstream returns a JSON array of lines, or { logs: [...] }.
	if (Array.isArray(data)) return data as string[];
	if (data && typeof data === 'object' && Array.isArray((data as Record<string, unknown>).logs)) {
		return (data as Record<string, unknown>).logs as string[];
	}
	if (typeof data === 'string') return data.split('\n');
	return [];
}

export async function clearLogs(name: string, instanceId = 'default'): Promise<void> {
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	await req(`${base}/process/${encodeURIComponent(name)}/logs`, { method: 'DELETE' });
}

/** Mutation helpers — invalidate ['processes'] on success, toast on error. */
export function processActionMutation(instanceId = 'default') {
	const client = useQueryClient();
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createMutation({
		mutationFn: async ({
			name,
			action
		}: {
			name: string;
			action: 'start' | 'restart' | 'stop';
		}) => {
			const method = action === 'stop' ? 'PATCH' : 'POST';
			await req(`${base}/process/${encodeURIComponent(name)}/${action}`, { method });
		},
		onSuccess: () => {
			void client.invalidateQueries({ queryKey: keys.processes(instanceId) });
			void client.invalidateQueries({ queryKey: keys.cluster });
		}
	});
}

export function stopAllMutation(instanceId = 'default') {
	const client = useQueryClient();
	const base =
		instanceId === 'default' ? '/api' : `/api/instances/${encodeURIComponent(instanceId)}`;
	return createMutation({
		mutationFn: () =>
			req(`${base}/processes/stop`, {
				method: 'PATCH',
				headers: { 'Content-Type': 'application/json' },
				// process-compose expects a JSON array of process names; [] = all.
				body: '[]'
			}),
		onSuccess: () => {
			void client.invalidateQueries({ queryKey: keys.processes(instanceId) });
			void client.invalidateQueries({ queryKey: keys.cluster });
		}
	});
}

/** Live states WebSocket. Returns a cleanup function. onEvent invalidates queries. */
export function connectStatesWS(
	onEvent: (ev: unknown) => void,
	instanceId = 'default'
): () => void {
	const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
	const path =
		instanceId === 'default'
			? '/api/states/ws'
			: `/api/instances/${encodeURIComponent(instanceId)}/states/ws`;
	const ws = new WebSocket(`${proto}//${location.host}${path}`);
	ws.onmessage = (e) => {
		try {
			onEvent(JSON.parse(e.data as string));
		} catch {
			onEvent(e.data);
		}
	};
	ws.onerror = () => {
		/* polling fallback keeps running via staleTime refetch */
	};
	return () => ws.close();
}

/** Live logs WebSocket for one process. */
export function connectLogsWS(
	name: string,
	onLine: (line: string) => void,
	onClose?: () => void,
	instanceId = 'default'
): () => void {
	const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
	const path =
		instanceId === 'default'
			? '/api/logs/ws'
			: `/api/instances/${encodeURIComponent(instanceId)}/logs/ws`;
	const ws = new WebSocket(`${proto}//${location.host}${path}?name=${encodeURIComponent(name)}`);
	ws.onmessage = (e) => {
		try {
			const data = JSON.parse(e.data as string);
			if (typeof data === 'string') onLine(data);
			else if (data?.log) onLine(String(data.log));
			else if (data?.line) onLine(String(data.line));
			else onLine(String(e.data));
		} catch {
			onLine(String(e.data));
		}
	};
	ws.onclose = () => onClose?.();
	ws.onerror = () => onClose?.();
	return () => ws.close();
}

export function formatUptime(seconds?: number): string {
	if (seconds == null) return '—';
	if (seconds < 60) return `${Math.floor(seconds)}s`;
	const m = Math.floor(seconds / 60);
	if (m < 60) return `${m}m`;
	const h = Math.floor(m / 60);
	if (h < 24) return `${h}h ${m % 60}m`;
	return `${Math.floor(h / 24)}d ${h % 24}h`;
}

const SECRET_KEYS = /token|secret|password|passwd|key|auth|credential/i;

export function maskEnvValue(key: string, value: string): string {
	return SECRET_KEYS.test(key) ? '••••••••' : value;
}
