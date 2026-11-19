<script lang="ts">
	import type { Snippet } from 'svelte';
	import { getStreamClient } from '#lib/machine.ts';

	interface Props {
		/** Name of the camera component in the machine config. */
		name: string;
		/** Accessible description of the feed. */
		label?: string;
		/** Flip the feed horizontally, like a mirror. */
		mirror?: boolean;
		/** Drawn over the video once it's live (e.g. framing guides). */
		children?: Snippet;
	}

	const { name, label = 'Live camera feed', mirror = false, children }: Props = $props();

	let video = $state<HTMLVideoElement>();
	let status = $state<'connecting' | 'live' | 'error'>('connecting');
	let error = $state<string>();

	$effect(() => {
		if (!video) return;
		const el = video;
		const camera = name;
		let cancelled = false;
		status = 'connecting';
		error = undefined;

		const client = getStreamClient();
		client
			.then((streams) => streams.getStream(camera))
			.then((stream) => {
				if (cancelled) return;
				el.srcObject = stream;
				status = 'live';
			})
			.catch((err: Error) => {
				if (cancelled) return;
				status = 'error';
				error = err.message;
			});

		return () => {
			cancelled = true;
			el.srcObject = null;
			// Tell the machine to stop sending video we're no longer showing.
			client.then((streams) => streams.remove(camera)).catch(() => {});
		};
	});
</script>

<div class="relative aspect-video w-full overflow-hidden bg-gray-800">
	<video
		bind:this={video}
		aria-label={label}
		autoplay
		muted
		playsinline
		class={['size-full object-cover', mirror && '-scale-x-100', status !== 'live' && 'invisible']}
	></video>
	{#if status === 'live'}
		{@render children?.()}
	{:else}
		<p
			class="absolute inset-0 grid place-items-center p-4 text-center font-mono text-sm text-gray-400"
			role={status === 'error' ? 'alert' : 'status'}
		>
			{status === 'error' ? `Couldn't start the camera: ${error}` : 'Starting camera…'}
		</p>
	{/if}
</div>
