<script lang="ts">
	import type { Snippet } from 'svelte';

	/** Longest side of a captured photo, in pixels; keeps the upload to the machine small. */
	const MAX_CAPTURE_SIDE = 1280;

	interface Props {
		/** Accessible description of the feed. */
		label?: string;
		/** Flip the feed horizontally, like a mirror. Captured photos are never flipped. */
		mirror?: boolean;
		/** True once the camera is showing video, so `capture` will work. */
		live?: boolean;
		/** Drawn over the video once it's live (e.g. framing guides). */
		children?: Snippet;
	}

	let {
		label = 'Live camera feed',
		mirror = false,
		live = $bindable(false),
		children
	}: Props = $props();

	let video = $state<HTMLVideoElement>();
	let status = $state<'connecting' | 'live' | 'error'>('connecting');
	let error = $state<string>();

	$effect(() => {
		live = status === 'live';
	});

	function describe(err: unknown): string {
		const name = (err as Error).name;
		if (name === 'NotAllowedError') {
			return 'camera access was denied. Allow it for this site in the browser settings.';
		}
		if (name === 'NotFoundError' || name === 'OverconstrainedError') {
			return 'this device has no front camera.';
		}
		return (err as Error).message;
	}

	// Show this device's own front camera (the kiosk iPad's), not one on the machine.
	$effect(() => {
		if (!video) return;
		const el = video;
		let cancelled = false;
		let stream: MediaStream | undefined;
		status = 'connecting';
		error = undefined;

		// Browsers only expose the camera on secure pages (https or localhost).
		if (!navigator.mediaDevices?.getUserMedia) {
			status = 'error';
			error = 'this page needs to be opened over https to use the camera.';
			return;
		}

		navigator.mediaDevices
			.getUserMedia({
				audio: false,
				video: { facingMode: 'user', width: { ideal: 1280 }, height: { ideal: 720 } }
			})
			.then(async (media) => {
				if (cancelled) {
					media.getTracks().forEach((track) => track.stop());
					return;
				}
				stream = media;
				el.srcObject = media;
				await el.play();
				if (!cancelled) status = 'live';
			})
			.catch((err: unknown) => {
				if (cancelled) return;
				status = 'error';
				error = describe(err);
			});

		return () => {
			cancelled = true;
			el.srcObject = null;
			// Turn the camera (and its indicator light) off when we stop showing it.
			stream?.getTracks().forEach((track) => track.stop());
		};
	});

	/**
	 * Take a still of the current frame as a JPEG, unmirrored and at most 1280px on its long side.
	 * The still is cropped to what the feed shows (it covers a 16:9 box), so it matches the
	 * preview even when the camera delivers a different shape, e.g. a portrait frame on an iPad.
	 */
	export async function capture(): Promise<Blob> {
		if (!video || status !== 'live' || !video.videoWidth) {
			throw new Error('The camera is not ready yet.');
		}
		const { videoWidth, videoHeight } = video;
		// Center-crop the frame to the box's aspect ratio, like `object-cover` does.
		const boxAspect = video.clientWidth / video.clientHeight || 16 / 9;
		let sourceWidth = videoWidth;
		let sourceHeight = videoHeight;
		if (videoWidth / videoHeight > boxAspect) {
			sourceWidth = videoHeight * boxAspect;
		} else {
			sourceHeight = videoWidth / boxAspect;
		}
		const sourceX = (videoWidth - sourceWidth) / 2;
		const sourceY = (videoHeight - sourceHeight) / 2;

		const scale = Math.min(1, MAX_CAPTURE_SIDE / Math.max(sourceWidth, sourceHeight));
		const canvas = document.createElement('canvas');
		canvas.width = Math.round(sourceWidth * scale);
		canvas.height = Math.round(sourceHeight * scale);
		const context = canvas.getContext('2d');
		if (!context) throw new Error("Couldn't read the camera frame.");
		context.drawImage(
			video,
			sourceX,
			sourceY,
			sourceWidth,
			sourceHeight,
			0,
			0,
			canvas.width,
			canvas.height
		);
		return new Promise((resolve, reject) => {
			canvas.toBlob(
				(blob) => (blob ? resolve(blob) : reject(new Error("Couldn't encode the photo."))),
				'image/jpeg',
				0.9
			);
		});
	}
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
