<script lang="ts">
	import { queueStatus, type JobSummary, type QueueStatus } from '#lib/drawbot.ts';
	import { getMachine } from '#lib/machine.ts';
	import { MachineConnectionEvent } from '@viamrobotics/sdk';

	interface Props {
		connectionStatus: MachineConnectionEvent;
	}

	const { connectionStatus }: Props = $props();

	/** Delay between queue refreshes while the dialog is open. */
	const POLL_INTERVAL_MS = 1000;

	let dialog = $state<HTMLDialogElement>();
	let open = $state(false);
	let version = $state<string>();
	let versionError = $state<string>();
	let queue = $state<QueueStatus>();
	let queueError = $state<string>();

	const connectionLabels: Record<MachineConnectionEvent, string> = {
		[MachineConnectionEvent.CONNECTING]: 'Connecting',
		[MachineConnectionEvent.CONNECTED]: 'Connected',
		[MachineConnectionEvent.DISCONNECTING]: 'Disconnecting',
		[MachineConnectionEvent.DISCONNECTED]: 'Disconnected',
		[MachineConnectionEvent.DIALING]: 'Dialing',
		[MachineConnectionEvent.RECONNECTING]: 'Reconnecting',
		[MachineConnectionEvent.RECONNECTION_FAILED]: 'Reconnection failed'
	};

	const jobs = $derived(queue ? [...(queue.active ? [queue.active] : []), ...queue.waiting] : []);

	// While open, fetch the version once and keep the queue fresh.
	$effect(() => {
		if (!open) return;
		void loadVersion();
		// Wait for each refresh to finish before scheduling the next, so slow
		// responses can't pile up or land out of order.
		let stopped = false;
		let timeout: ReturnType<typeof setTimeout>;
		const poll = async () => {
			await loadQueue();
			if (!stopped) timeout = setTimeout(poll, POLL_INTERVAL_MS);
		};
		void poll();
		return () => {
			stopped = true;
			clearTimeout(timeout);
		};
	});

	async function loadVersion(): Promise<void> {
		try {
			const { platform, version: v } = await (await getMachine()).getVersion();
			version = `${platform} ${v}`;
			versionError = undefined;
		} catch (err) {
			versionError = `Couldn't load: ${(err as Error).message}`;
		}
	}

	async function loadQueue(): Promise<void> {
		try {
			queue = await queueStatus();
			queueError = undefined;
		} catch (err) {
			queueError = `Couldn't load: ${(err as Error).message}`;
		}
	}

	function show(): void {
		dialog?.showModal();
		open = true;
	}

	function describe(job: JobSummary): string {
		const kind = job.kind === 'portrait' ? 'Portrait' : 'Name tag';
		return job.name ? `${kind} for ${job.name}` : kind;
	}

	function progress(job: JobSummary): string {
		if (job.kind !== 'portrait' || !job.polylines_total) return job.state;
		return `${job.state} · ${job.polylines_done ?? 0}/${job.polylines_total} strokes`;
	}
</script>

<button
	type="button"
	class="fixed top-4 right-4 z-20 cursor-pointer text-gray-400 hover:text-white"
	aria-label="System info"
	onclick={show}
>
	<svg viewBox="0 0 24 24" class="size-6" fill="none" stroke="currentColor" stroke-width="2">
		<circle cx="12" cy="12" r="10" />
		<path d="M12 16v-4M12 8h.01" stroke-linecap="round" />
	</svg>
</button>

<!-- Clicking the backdrop (the dialog element itself, outside its content) closes it. -->
<dialog
	bind:this={dialog}
	class="m-auto w-full max-w-lg border-4 border-double border-green-500 bg-black p-0 font-mono text-gray-300 backdrop:bg-black/70"
	onclose={() => (open = false)}
	onclick={(e) => e.target === dialog && dialog.close()}
>
	<div class="flex flex-col gap-6 p-6">
		<header class="flex items-center justify-between">
			<h2 class="text-xl text-white">System info</h2>
			<button
				type="button"
				class="cursor-pointer self-start text-gray-400 hover:text-white"
				aria-label="Close"
				onclick={() => dialog?.close()}>✕</button
			>
		</header>

		<dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
			<dt class="text-gray-500">Connection</dt>
			<dd
				class={connectionStatus === MachineConnectionEvent.CONNECTED
					? 'text-green-500'
					: 'text-red-400'}
			>
				{connectionLabels[connectionStatus]}
			</dd>
			<dt class="text-gray-500">Version</dt>
			<dd>
				{#if versionError}
					<span class="text-red-400">{versionError}</span>
				{:else}
					{version ?? '…'}
				{/if}
			</dd>
		</dl>

		<section>
			<h3 class="mb-2 text-gray-500">Queue</h3>
			{#if queueError}
				<p class="text-sm text-red-400" role="alert">{queueError}</p>
			{:else if !queue}
				<p>…</p>
			{:else if jobs.length === 0}
				<p>Nothing queued.</p>
			{:else}
				<ol class="flex max-h-80 flex-col gap-2 overflow-y-auto">
					{#each jobs as job (job.job_id)}
						<li class="flex justify-between gap-4 border-b border-gray-800 pb-2">
							<span class={[job.state === 'active' && 'text-green-500']}>{describe(job)}</span>
							<span class="text-sm text-gray-500">{progress(job)}</span>
						</li>
					{/each}
				</ol>
			{/if}
		</section>
	</div>
</dialog>
