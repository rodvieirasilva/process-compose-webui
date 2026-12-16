// Shareable single-page state. There is no router: the query string is the
// route, so a URL can point at a view, a search, or a specific log filter.
export type ProcessFilter = 'all' | 'Running' | 'Stopped' | 'Failed';
export type LogStream = 'all' | 'stdout' | 'stderr';
export type DrawerTab = 'logs' | 'details' | 'history';

const initial = new URLSearchParams(location.search);
const asBool = (v: string | null, fallback: boolean) => (v == null ? fallback : v === '1');

export const uiParams = $state({
	instance: initial.get('instance') ?? 'all',
	q: initial.get('q') ?? '',
	state: (initial.get('state') ?? 'all') as ProcessFilter,
	process: initial.get('process') ?? '',
	pi: initial.get('pi') ?? '',
	tab: (initial.get('tab') ?? 'logs') as DrawerTab,
	lf: initial.get('lf') ?? '',
	stream: (initial.get('stream') ?? 'all') as LogStream,
	follow: asBool(initial.get('follow'), true),
	wrap: asBool(initial.get('wrap'), false),
	alerts: asBool(initial.get('alerts'), false)
});

const DEFAULTS: Record<string, unknown> = {
	instance: 'all',
	q: '',
	state: 'all',
	process: '',
	pi: '',
	tab: 'logs',
	lf: '',
	stream: 'all',
	follow: true,
	wrap: false,
	alerts: false
};

// Write the non-default values back to the URL (replace: typing shouldn't
// create a history entry per keystroke).
export function syncUrl() {
	const u = new URL(location.href);
	const p = new URLSearchParams();
	for (const [k, def] of Object.entries(DEFAULTS)) {
		const v = (uiParams as Record<string, unknown>)[k];
		if (v === def || v === '' || v == null) continue;
		p.set(k, typeof v === 'boolean' ? (v ? '1' : '0') : String(v));
	}
	u.search = p.toString();
	history.replaceState({}, '', u);
}

// Re-read the URL after back/forward.
export function loadUrl() {
	const q = new URLSearchParams(location.search);
	uiParams.instance = q.get('instance') ?? 'all';
	uiParams.q = q.get('q') ?? '';
	uiParams.state = (q.get('state') ?? 'all') as ProcessFilter;
	uiParams.process = q.get('process') ?? '';
	uiParams.pi = q.get('pi') ?? '';
	uiParams.tab = (q.get('tab') ?? 'logs') as DrawerTab;
	uiParams.lf = q.get('lf') ?? '';
	uiParams.stream = (q.get('stream') ?? 'all') as LogStream;
	uiParams.follow = asBool(q.get('follow'), true);
	uiParams.wrap = asBool(q.get('wrap'), false);
	uiParams.alerts = asBool(q.get('alerts'), false);
}

export function openProcess(name: string, instanceId: string) {
	uiParams.process = name;
	uiParams.pi = instanceId;
	uiParams.tab = 'logs';
}

export function closeProcess() {
	uiParams.process = '';
	uiParams.pi = '';
}
