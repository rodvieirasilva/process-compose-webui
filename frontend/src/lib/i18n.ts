// English (en-US) copy, externalized so other locales can be added
// without touching components (ai-utils frontend checklist: i18n-ready).
export const strings = {
	appTitle: 'process-compose-webui',
	searchPlaceholder: 'Search…  ( / )',
	searchLabel: 'Search processes',
	alertsLabel: 'Alerts',
	themeLabel: 'Toggle dark / light mode',
	processesView: 'Processes',
	graphView: 'Graph',
	stopAll: 'Stop all',
	stopAllTitle: 'Stop all processes?',
	stopAllDescription:
		'This stops every process in the project, including this UI if managed by process-compose.',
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
	totalProcesses: 'Total',
	footerNote: '',
	live: 'Live',
	polling: 'Polling'
} as const;

export type Strings = typeof strings;
