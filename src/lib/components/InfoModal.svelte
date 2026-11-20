<script lang="ts">
	import {
		getManualMode,
		goHome,
		pauseQueue,
		queueStatus,
		resumeQueue,
		setManualMode,
		type JobSummary,
		type PaperWait,
		type QueueStatus
	} from '#lib/drawbot.ts';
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
	/** The arm's manual mode, read only while paused; undefined when unknown. */
	let manualMode = $state<boolean>();
	/** The control whose request is in flight, so its button can show it. */
	let busy = $state<'pause' | 'resume' | 'home' | 'manual'>();
	let controlError = $state<string>();

	const paused = $derived(queue?.paused !== undefined);
	const needsPaper = $derived(queue?.needs_paper ?? []);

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
		if (!queue?.paused) {
			manualMode = undefined;
			return;
		}
		try {
			manualMode = await getManualMode();
		} catch {
			manualMode = undefined;
		}
	}

	async function control(name: NonNullable<typeof busy>, action: () => Promise<unknown>) {
		busy = name;
		controlError = undefined;
		try {
			await action();
		} catch (err) {
			controlError = (err as Error).message;
		} finally {
			busy = undefined;
		}
		await loadQueue();
	}

	function show(): void {
		dialog?.showModal();
		open = true;
	}

	function describePaperWait(wait: PaperWait): string {
		const sheets = wait.kind === 'card' ? 'portrait cards' : 'name tags';
		if (wait.error) {
			return `Couldn't look for ${sheets}: ${wait.error}. More paper won't fix this; check the paper finder, then resume.`;
		}
		const since = new Date(wait.since).toLocaleTimeString();
		return `Out of ${sheets} since ${since}. Put more down, then resume.`;
	}

	function describe(job: JobSummary): string {
		const kind = { portrait: 'Portrait', name_tag: 'Name tag', text: 'Text' }[job.kind];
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
	class="m-auto w-full max-w-lg border-4 border-double border-green-500 bg-black p-0 font-mono text-gray-400 backdrop:bg-black/70"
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
				onclick={() => dialog?.close()}
			>
				✕
			</button>
		</header>

		<dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
			<dt class="text-gray-400">Connection</dt>
			<dd
				class={connectionStatus === MachineConnectionEvent.CONNECTED
					? 'text-green-500'
					: 'text-red-400'}
			>
				{connectionLabels[connectionStatus]}
			</dd>
			<dt class="text-gray-400">Version</dt>
			<dd>
				{#if versionError}
					<span class="text-red-400">{versionError}</span>
				{:else}
					{version ?? '…'}
				{/if}
			</dd>
		</dl>

		<section class="flex flex-col gap-2">
			<h3 class="text-gray-400">Arm</h3>
			<div class="flex flex-wrap gap-2">
				{#if paused}
					<button
						type="button"
						class="cursor-pointer border border-green-500 px-3 py-1 text-green-500 hover:bg-green-500 hover:text-black disabled:cursor-not-allowed disabled:opacity-50"
						disabled={busy !== undefined || manualMode === true}
						onclick={() => control('resume', resumeQueue)}
					>
						{busy === 'resume' ? 'Resuming…' : 'Resume'}
					</button>
					<button
						type="button"
						class="cursor-pointer border border-gray-500 px-3 py-1 text-white hover:bg-gray-500 hover:text-black disabled:cursor-not-allowed disabled:opacity-50"
						disabled={busy !== undefined || manualMode === true}
						onclick={() => control('home', goHome)}
					>
						{busy === 'home' ? 'Going home…' : 'Home'}
					</button>
					<button
						type="button"
						class={[
							'cursor-pointer border px-3 py-1 disabled:cursor-not-allowed disabled:opacity-50',
							manualMode
								? 'border-yellow-400 bg-yellow-400 text-black'
								: 'border-yellow-400 text-yellow-400 hover:bg-yellow-400 hover:text-black'
						]}
						aria-pressed={manualMode === true}
						disabled={busy !== undefined || manualMode === undefined}
						onclick={() => control('manual', () => setManualMode(!manualMode))}
					>
						{#if busy === 'manual'}
							…
						{:else}
							Manual mode: {manualMode === undefined ? '?' : manualMode ? 'on' : 'off'}
						{/if}
					</button>
				{:else}
					<button
						type="button"
						class="cursor-pointer border border-red-400 px-3 py-1 text-red-400 hover:bg-red-400 hover:text-black disabled:cursor-not-allowed disabled:opacity-50"
						disabled={busy !== undefined || !queue}
						onclick={() => control('pause', pauseQueue)}
					>
						{busy === 'pause' ? 'Pausing…' : 'Pause'}
					</button>
					{#if needsPaper.length > 0}
						<button
							type="button"
							class="cursor-pointer border border-green-500 px-3 py-1 text-green-500 hover:bg-green-500 hover:text-black disabled:cursor-not-allowed disabled:opacity-50"
							disabled={busy !== undefined}
							onclick={() => control('resume', resumeQueue)}
						>
							{busy === 'resume' ? 'Resuming…' : 'Paper is down'}
						</button>
					{/if}
				{/if}
			</div>
			{#each needsPaper as wait (wait.kind)}
				<p class="text-sm text-yellow-400" role="status">{describePaperWait(wait)}</p>
			{/each}
			{#if paused}
				<p class="text-sm text-yellow-400">
					{manualMode
						? 'Manual mode is on. Turn it off to resume.'
						: `Paused since ${new Date(queue!.paused!.since).toLocaleTimeString()}.`}
				</p>
			{/if}
			{#if controlError}
				<p class="text-sm text-red-400" role="alert">{controlError}</p>
			{/if}
		</section>

		<section>
			<h3 class="mb-2 text-gray-400">Queue</h3>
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
							<span class="text-sm text-gray-400">{progress(job)}</span>
						</li>
					{/each}
				</ol>
			{/if}
		</section>
	</div>
</dialog>
