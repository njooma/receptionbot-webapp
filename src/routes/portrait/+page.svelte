<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import CameraFeed from '#lib/components/CameraFeed.svelte';
	import FaceGuide from '#lib/components/FaceGuide.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import { enqueuePortrait, latestImage, capturePhoto as robotCapturePhoto } from '#lib/drawbot.ts';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	const host = $derived(page.state.host || 'your host');
	let isCapturing = $state(false);
	let timeRemaining = $state(3);
	let capturedImage = $state<Uint8Array>();
	const capturedImageUrl = $derived(
		capturedImage && URL.createObjectURL(new Blob([new Uint8Array(capturedImage)]))
	);

	// Release the previous object URL whenever the image changes (and on unmount).
	$effect(() => {
		const url = capturedImageUrl;
		return () => {
			if (url) URL.revokeObjectURL(url);
		};
	});

	async function capturePhoto(): Promise<void> {
		isCapturing = true;
		try {
			// Show 3, 2, 1 for a second each, then take the photo.
			for (timeRemaining = 3; timeRemaining > 0; timeRemaining -= 1) {
				await new Promise((resolve) => setTimeout(resolve, 1000));
			}
			await robotCapturePhoto();
			capturedImage = await latestImage();
		} finally {
			isCapturing = false;
		}
	}

	function retake(): void {
		capturedImage = undefined;
	}

	async function drawPortrait(): Promise<void> {
		if (capturedImage) {
			await enqueuePortrait(page.state.guest);
		}
	}
</script>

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
				Would you like <strong class="font-mono">a portrait</strong>?
			</h1>
			<p>The robot can draw a portrait of you, ready to pick up at the end of your visit.</p>
		</div>
		<div>
			{#if capturedImageUrl}
				<img src={capturedImageUrl} alt="Your captured portrait" class="-scale-x-100 transform" />
				<div class="mt-2 flex flex-row gap-2">
					<Button variant="secondary" onclick={() => retake()}>Retake</Button>
					<Button variant="primary" onclick={() => drawPortrait()}>Looks good!</Button>
				</div>
			{:else}
				<CameraFeed name="webcam" label="Live preview of your portrait" mirror>
					<FaceGuide />
					{#if isCapturing}
						<div class="absolute inset-0 flex items-center justify-center">
							<FlickerText text={timeRemaining.toFixed()} size="xl" />
						</div>
					{/if}
				</CameraFeed>
				<Button class="mt-2" variant="primary" disabled={isCapturing} onclick={() => capturePhoto()}
					>Take photo</Button
				>
			{/if}
		</div>
	</section>
	{#if !page.state.guest || !page.state.host}
		<a href={resolve('/')} class="mt-auto mb-4">
			<Button variant="outline">Check in</Button>
		</a>
	{/if}
</main>
