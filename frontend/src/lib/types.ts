// Types mirror what process-compose returns (via the Go BFF).
// Only fields the API actually provides are listed — no CPU/mem is faked:
// /process/info may not return them, and the BFF omits them when absent.

export type ProcessState =
	'Running' | 'Completed' | 'Failed' | 'Stopped' | 'Pending' | 'Disabled' | 'Error' | string;

export interface ProcessInfo {
	name: string;
	namespace?: string;
	state?: ProcessState;
	is_running?: boolean;
	pid?: number;
	uptime?: number; // seconds
	restarts?: number;
	ports?: number[] | string[];
	health?: string;
	// Fields below come from /process/:name (merged by the BFF).
	command?: string;
	working_dir?: string;
	environment?: string[] | Record<string, string>;
	depends_on?: Record<string, { condition?: string }>;
	restart?: string;
	readiness_probe?: unknown;
	log_location?: string;
	// Optional info fields — only present when /process/info returns them.
	cpu?: number;
	mem?: number;
	// Last error / stderr tail, when the process crashed.
	error?: string;
	stderr_tail?: string;
	// Set by the UI when listing processes across instances.
	instanceId?: string;
	instanceLabel?: string;
	// process-compose v1.x readiness fields.
	is_ready?: string;
	has_ready_probe?: boolean;
	[key: string]: unknown;
}

export interface HistoryEntry {
	ts: string;
	instance_id?: string;
	name: string;
	from: string;
	to: string;
	pid?: number;
	stderr_tail?: string;
}

export interface GraphNode {
	name: string;
	namespace?: string;
	state?: ProcessState;
	[key: string]: unknown;
}

export interface GraphEdge {
	from: string;
	to: string;
}

export interface Graph {
	nodes?: GraphNode[];
	edges?: GraphEdge[];
	[key: string]: unknown;
}

export interface Instance {
	id: string;
	name: string;
	label: string;
	color: string;
	api_url: string;
	enabled: boolean;
	tags?: string[];
	has_token: boolean;
}

export interface ClusterInstance {
	id: string;
	name: string;
	label: string;
	color: string;
	reachable: boolean;
	error?: string;
	running: number;
	stopped: number;
	failed: number;
	processes: ProcessInfo[];
}

export interface Cluster {
	instances: ClusterInstance[];
	running: number;
	stopped: number;
	failed: number;
	total: number;
}

export interface VersionInfo {
	version: string;
	commit: string;
	built_at_utc: string;
	release_url: string;
}

export interface UIConfig {
	title: string;
	footer_note?: string;
	highlight_process?: string;
	highlight_label?: string;
}
