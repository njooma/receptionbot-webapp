<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import CameraFeed from '#lib/components/CameraFeed.svelte';
	import FaceGuide from '#lib/components/FaceGuide.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import { enqueuePortrait } from '#lib/drawbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	const IDLE_TIMEOUT_MS = 60_000;

	const host = $derived(page.state.host || 'your host');
	let lastActivity = $state(Date.now());
	let isCapturing = $state(false);
	let isEnqueuing = $state(false);
	let enqueueError = $state<string>();
	let timeRemaining = $state(3);
	let camera = $state<CameraFeed>();
	let cameraLive = $state(false);
	let captureError = $state<string>();
	let capturedImage = $state<Blob>();
	const capturedImageUrl = $derived(capturedImage && URL.createObjectURL(capturedImage));

	// Release the previous object URL whenever the image changes (and on unmount).
	$effect(() => {
		const url = capturedImageUrl;
		return () => {
			if (url) URL.revokeObjectURL(url);
		};
	});

	async function capturePhoto(): Promise<void> {
		isCapturing = true;
		captureError = undefined;
		try {
			// Show 3, 2, 1 for a second each, then take the photo.
			for (timeRemaining = 3; timeRemaining > 0; timeRemaining -= 1) {
				await new Promise((resolve) => setTimeout(resolve, 1000));
			}
			if (!camera) throw new Error('The camera is not ready yet.');
			capturedImage = await camera.capture();
		} catch (err) {
			captureError = `Couldn't take the photo: ${(err as Error).message}`;
		} finally {
			isCapturing = false;
		}
	}

	function retake(): void {
		capturedImage = undefined;
		enqueueError = undefined;
	}

	async function drawPortrait(): Promise<void> {
		if (capturedImage) {
			isEnqueuing = true;
			enqueueError = undefined;
			try {
				await enqueuePortrait(capturedImage, page.state.guest);
			} catch (err) {
				// Stay on the page so the guest can see the error and try again.
				enqueueError = `Couldn't queue your portrait: ${(err as Error).message}`;
				return;
			} finally {
				isEnqueuing = false;
			}
		}
		await goto(resolve('/'));
	}

	// After a minute without interaction, approve any captured photo and hand the
	// kiosk back to the check-in page for the next guest. The timer restarts on
	// any activity (or a new error), and is paused while a photo is being taken
	// or a portrait is being queued.
	$effect(() => {
		void lastActivity;
		void enqueueError;
		if (isCapturing || isEnqueuing) return;
		const timeout = setTimeout(() => void onIdle(), IDLE_TIMEOUT_MS);
		return () => clearTimeout(timeout);
	});

	async function onIdle(): Promise<void> {
		// If queueing already failed, leave the error up for one idle period, then
		// reset for the next guest rather than retrying indefinitely.
		if (enqueueError) {
			await goto(resolve('/'));
		} else {
			await drawPortrait();
		}
	}

	function onActivity(): void {
		lastActivity = Date.now();
	}
</script>

<svelte:window onpointerdown={onActivity} onkeydown={onActivity} onmousemove={onActivity} />

<main class="m-auto flex min-h-dvh w-3xl flex-col pt-6">
	{#if page.state.guest && page.state.host}
		<p class="my-6">
			Thanks, {page.state.guest}! We've let <strong class="font-mono text-green-500">{host}</strong> know
			you're here.
		</p>
	{/if}
	<FlickerText text="Portrait" size="lg" overlaySize="text-5xl" />

	<section class="m-auto mt-6 flex flex-col gap-4 border-4 border-double border-green-500 p-6">
		<div>
			<h1 class="text-2xl">
				Would you like a <strong class="font-mono">portrait</strong>?
			</h1>
			<p>The robot can draw a portrait of you, ready to pick up in about 2 minutes.</p>
		</div>
		<div>
			{#if capturedImageUrl}
				<img
					src={capturedImageUrl}
					alt="Your captured portrait"
					class="aspect-video w-full -scale-x-100 transform bg-gray-800 object-cover"
				/>
				<div class="mt-2 flex flex-row gap-2">
					<Button variant="secondary" disabled={isEnqueuing} onclick={() => retake()}>
						Retake
					</Button>
					<Button variant="primary" disabled={isEnqueuing} onclick={() => drawPortrait()}>
						Looks good!
					</Button>
				</div>
				{#if enqueueError}
					<p class="mt-2 font-mono text-sm text-red-400" role="alert">{enqueueError}</p>
				{/if}
			{:else}
				<CameraFeed
					bind:this={camera}
					bind:live={cameraLive}
					label="Live preview of your portrait"
					mirror
				>
					<FaceGuide />
					{#if isCapturing}
						<div class="absolute inset-0 flex items-center justify-center">
							<FlickerText text={timeRemaining.toFixed()} size="xl" />
						</div>
					{/if}
				</CameraFeed>
				<Button
					class="mt-2"
					variant="primary"
					disabled={isCapturing || !cameraLive}
					onclick={() => capturePhoto()}
				>
					Take photo
				</Button>
				{#if captureError}
					<p class="mt-2 font-mono text-sm text-red-400" role="alert">{captureError}</p>
				{/if}
				<div class="mt-2 text-center text-gray-300">
					You will get a <span class="font-mono text-green-500">3 second</span> countdown
				</div>
			{/if}
		</div>
	</section>
	<a href={resolve('/')} class="mt-auto mb-4">
		<Button variant="outline" disabled={isCapturing || isEnqueuing}>Check in</Button>
	</a>
</main>
