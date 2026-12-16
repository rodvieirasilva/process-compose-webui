<script lang="ts">
	import { Play, RotateCw, Square } from 'lucide-svelte';
	import { processActionMutation } from '../api';
	import { toast } from './Toasts.svelte';

	let {
		name,
		instanceId,
		state,
		onStopRequest
	}: {
		name: string;
		instanceId?: string;
		state?: string;
		onStopRequest: () => void;
	} = $props();

	// One mutation per row, bound to that row's instance (not the default).
	// The row is keyed by instance+name, so this component is recreated when
	// either changes and the initial capture is correct.
	// svelte-ignore state_referenced_locally
	const action = processActionMutation(instanceId ?? 'default');

	function doAction(act: 'start' | 'restart' | 'stop') {
		$action.mutate(
			{ name, action: act },
			{ onError: (e) => toast('error', `${act} ${name} failed: ${e.message}`) }
		);
	}
</script>

<div class="flex justify-end gap-1">
	<button
		class="rounded-lg border border-border p-1.5 hover:bg-muted disabled:opacity-40"
		disabled={state === 'Running'}
		aria-label="Start {name}"
		title="Start"
		onclick={(e) => {
			e.stopPropagation();
			doAction('start');
		}}
	>
		<Play class="h-4 w-4" />
	</button>
	<button
		class="rounded-lg border border-border p-1.5 hover:bg-muted"
		aria-label="Restart {name}"
		title="Restart"
		onclick={(e) => {
			e.stopPropagation();
			doAction('restart');
		}}
	>
		<RotateCw class="h-4 w-4" />
	</button>
	<button
		class="rounded-lg border border-border p-1.5 hover:bg-muted disabled:opacity-40"
		disabled={state === 'Stopped'}
		aria-label="Stop {name}"
		title="Stop"
		onclick={(e) => {
			e.stopPropagation();
			onStopRequest();
		}}
	>
		<Square class="h-4 w-4" />
	</button>
</div>
