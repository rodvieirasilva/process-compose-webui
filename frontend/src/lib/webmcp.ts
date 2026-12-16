// WebMCP (navigator.modelContext) registration for browser-based AI agents.
// Exposes cluster and process control tools when the browser supports WebMCP.

interface ModelContextTool {
	name: string;
	description: string;
	inputSchema: Record<string, unknown>;
	annotations?: { readOnlyHint?: boolean; destructiveHint?: boolean };
	execute: (args: Record<string, unknown>) => Promise<unknown>;
}

interface NavigatorWithModelContext extends Navigator {
	modelContext?: {
		registerTool?: (tool: ModelContextTool) => void;
	};
}

async function callJSON(path: string, init?: RequestInit): Promise<unknown> {
	const res = await fetch(path, init);
	const text = await res.text();
	if (!res.ok) throw new Error(text || `HTTP ${res.status}`);
	try {
		return JSON.parse(text);
	} catch {
		return { text };
	}
}

export function registerWebMCP(): void {
	const nav = navigator as NavigatorWithModelContext;
	const register = nav.modelContext?.registerTool;
	if (typeof register !== 'function') return;

	const tools: ModelContextTool[] = [
		{
			name: 'cluster_status',
			description: 'Get aggregated status and processes across all configured instances',
			inputSchema: { type: 'object', properties: {} },
			annotations: { readOnlyHint: true, destructiveHint: false },
			execute: () => callJSON('/api/cluster')
		},
		{
			name: 'process_list',
			description: 'List processes for one instance',
			inputSchema: {
				type: 'object',
				properties: { instance: { type: 'string', description: 'Instance ID' } },
				required: ['instance']
			},
			annotations: { readOnlyHint: true, destructiveHint: false },
			execute: (args) =>
				callJSON(`/api/instances/${encodeURIComponent(String(args.instance))}/processes`)
		},
		{
			name: 'process_start',
			description: 'Start a stopped process on an instance',
			inputSchema: {
				type: 'object',
				properties: {
					instance: { type: 'string' },
					process: { type: 'string' }
				},
				required: ['instance', 'process']
			},
			annotations: { readOnlyHint: false, destructiveHint: false },
			execute: (args) =>
				callJSON(
					`/api/instances/${encodeURIComponent(String(args.instance))}/process/${encodeURIComponent(String(args.process))}/start`,
					{ method: 'POST' }
				)
		},
		{
			name: 'process_stop',
			description: 'Stop a running process on an instance',
			inputSchema: {
				type: 'object',
				properties: {
					instance: { type: 'string' },
					process: { type: 'string' }
				},
				required: ['instance', 'process']
			},
			annotations: { readOnlyHint: false, destructiveHint: true },
			execute: (args) =>
				callJSON(
					`/api/instances/${encodeURIComponent(String(args.instance))}/process/${encodeURIComponent(String(args.process))}/stop`,
					{ method: 'PATCH' }
				)
		},
		{
			name: 'process_restart',
			description: 'Restart a process on an instance',
			inputSchema: {
				type: 'object',
				properties: {
					instance: { type: 'string' },
					process: { type: 'string' }
				},
				required: ['instance', 'process']
			},
			annotations: { readOnlyHint: false, destructiveHint: true },
			execute: (args) =>
				callJSON(
					`/api/instances/${encodeURIComponent(String(args.instance))}/process/${encodeURIComponent(String(args.process))}/restart`,
					{ method: 'POST' }
				)
		}
	];

	for (const tool of tools) {
		try {
			register.call(nav.modelContext, tool);
		} catch {
			// Ignore duplicate registrations on hot reload.
		}
	}
}
