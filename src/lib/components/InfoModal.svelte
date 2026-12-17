<script lang="ts">
	import {
		cancelJob,
		closeGripper,
		goHome,
		openGripper,
		pauseQueue,
		resumeQueue,
		setManualMode,
		type JobSummary
	} from '#lib/drawbot.ts';
	import { getMachine } from '#lib/machine.ts';
	import {
		runControl as control,
		describePaperWait,
		describePause,
		queue as shared
	} from '#lib/queueState.svelte.ts';
	import { MachineConnectionEvent } from '@viamrobotics/sdk';

	interface Props {
		connectionStatus: MachineConnectionEvent;
	}

	const { connectionStatus }: Props = $props();

	let dialog = $state<HTMLDialogElement>();
	let version = $state<string>();
	let versionError = $state<string>();
	/** The job whose Cancel was pressed once and now asks to be pressed again. */
	let confirming = $state<string>();
	/** The job whose cancel request is in flight. */
	let cancelling = $state<string>();

	// The layout keeps the shared queue status fresh while connected.
	const queue = $derived(shared.status);
	const queueError = $derived(shared.error);
	const manualMode = $derived(shared.manualMode);
	const gripperClosed = $derived(shared.gripperClosed);
	const busy = $derived(shared.busy);
	const controlError = $derived(shared.controlError);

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

	async function loadVersion(): Promise<void> {
		try {
			const { platform, version: v } = await (await getMachine()).getVersion();
			version = `${platform} ${v}`;
			versionError = undefined;
		} catch (err) {
			versionError = `Couldn't load: ${(err as Error).message}`;
		}
	}

	function show(): void {
		dialog?.showModal();
		void loadVersion();
	}

	// Canceling can't be undone, so the first press only arms it.
	async function cancel(job: JobSummary): Promise<void> {
		if (confirming !== job.job_id) {
			confirming = job.job_id;
			return;
		}
		confirming = undefined;
		cancelling = job.job_id;
		await control('cancel', () => cancelJob(job.job_id));
		cancelling = undefined;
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
	onclick={(e) => e.target === dialog && dialog.close()}
	onclose={() => (confirming = undefined)}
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
						class="cursor-pointer border border-gray-500 px-3 py-1 text-white hover:bg-gray-500 hover:text-black disabled:cursor-not-allowed disabled:opacity-50"
						disabled={busy !== undefined || gripperClosed === undefined}
						onclick={() => control('gripper', gripperClosed ? openGripper : closeGripper)}
					>
						{#if busy === 'gripper'}
							{gripperClosed ? 'Opening gripper…' : 'Closing gripper…'}
						{:else if gripperClosed === undefined}
							Gripper: ?
						{:else}
							{gripperClosed ? 'Open gripper' : 'Close gripper'}
						{/if}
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
					{manualMode ? 'Manual mode is on. Turn it off to resume.' : describePause(queue!.paused!)}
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
						<li class="flex items-center gap-4 border-b border-gray-800 pb-2">
							<span class={['flex-1', job.state === 'active' && 'text-green-500']}>
								{describe(job)}
							</span>
							<span class="text-sm text-gray-400">{progress(job)}</span>
							<button
								type="button"
								class={[
									'cursor-pointer border px-2 text-sm disabled:cursor-not-allowed disabled:opacity-50',
									confirming === job.job_id
										? 'border-red-400 bg-red-400 text-black'
										: 'border-gray-600 text-gray-400 hover:border-red-400 hover:text-red-400'
								]}
								aria-label={confirming === job.job_id
									? `Confirm canceling ${describe(job)}`
									: `Cancel ${describe(job)}`}
								disabled={busy !== undefined}
								onclick={() => cancel(job)}
								onblur={() => confirming === job.job_id && (confirming = undefined)}
							>
								{#if cancelling === job.job_id}
									Canceling…
								{:else if confirming === job.job_id}
									Cancel?
								{:else}
									Cancel
								{/if}
							</button>
						</li>
					{/each}
				</ol>
			{/if}
		</section>
	</div>
</dialog>
