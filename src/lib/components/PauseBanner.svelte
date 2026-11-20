<script lang="ts">
	import { resumeQueue } from '#lib/drawbot.ts';
	import { describePaperWait, queue, runControl } from '#lib/queueState.svelte.ts';

	const paused = $derived(queue.status?.paused);
	const needsPaper = $derived(queue.status?.needs_paper ?? []);
</script>

{#if paused || needsPaper.length > 0}
	<div
		class="fixed inset-x-0 top-0 z-10 flex flex-wrap items-center gap-x-6 gap-y-2 border-b-4 border-double border-yellow-400 bg-black py-3 pr-14 pl-4 font-mono text-yellow-400"
		role="status"
	>
		<div class="flex flex-1 flex-col gap-1">
			{#if paused}
				<p class="text-white">
					Paused by staff since {new Date(paused.since).toLocaleTimeString()}.
				</p>
				{#if queue.manualMode}
					<p class="text-sm">Manual mode is on. Turn it off in System info to resume.</p>
				{/if}
			{/if}
			{#each needsPaper as wait (wait.kind)}
				<p class={paused ? 'text-sm' : 'text-white'}>{describePaperWait(wait)}</p>
			{/each}
			{#if queue.controlError}
				<p class="text-sm text-red-400" role="alert">{queue.controlError}</p>
			{/if}
		</div>
		<button
			type="button"
			class="cursor-pointer border border-green-500 px-3 py-1 text-green-500 hover:bg-green-500 hover:text-black disabled:cursor-not-allowed disabled:opacity-50"
			disabled={queue.busy !== undefined || (paused && queue.manualMode === true)}
			onclick={() => runControl('resume', resumeQueue)}
		>
			{#if queue.busy === 'resume'}
				Resuming…
			{:else if paused}
				Resume
			{:else}
				Paper is down
			{/if}
		</button>
	</div>
{/if}
