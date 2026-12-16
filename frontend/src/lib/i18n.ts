// English (en-US) copy, externalized so other locales can be added
// without touching components (ai-utils frontend checklist: i18n-ready).
export const strings = {
	appTitle: 'Moto Homelab',
	searchPlaceholder: 'Search…  ( / )',
	searchLabel: 'Search processes',
	alertsLabel: 'Alerts',
	themeLabel: 'Toggle dark / light mode',
	processesView: 'Processes',
	graphView: 'Graph',
	stopAll: 'Stop all',
	stopAllTitle: 'Stop all processes?',
	stopAllDescription:
		'This stops every process in the project, including AdGuard (DNS) and this UI.',
	stopAllConfirm: 'Stop all',
	loadingProcesses: 'Loading processes…',
	unreachable: 'Could not reach process-compose',
	unreachableHint: 'Check that process-compose is running and the token matches.',
	noHistory: 'No history recorded yet.',
	recentCrashes: 'Recent crashes & health failures',
	running: 'Running',
	stopped: 'Stopped',
	failed: 'Failed',
	all: 'All',
	adguardUptime: 'AdGuard uptime',
	footerNote: 'localhost only, via Tailscale',
	live: 'Live',
	polling: 'Polling'
} as const;

export type Strings = typeof strings;
