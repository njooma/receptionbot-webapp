<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { enqueueNameTag } from '#lib/drawbot.ts';
	import type { Guest } from '#lib/luma/index.ts';
	import { getEventNew, listGuests, type LumaEvent } from '#lib/receptionbot.ts';
	import { getSalientColorFromUrl } from '#lib/salientColor.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	let event = $state<LumaEvent>();
	let guests = $state<Guest[]>([]);
	let loading = $state(true);
	let loadError = $state<string>();

	const DEFAULT_EVENT_COLOR = 'var(--color-green-500)';
	// Give up on the cover image after this long so a slow CDN can't hold the page on "Loading…".
	const COVER_COLOR_TIMEOUT_MS = 5_000;
	let eventColor = $state(DEFAULT_EVENT_COLOR);

	let query = $state('');
	let dialog = $state<HTMLDialogElement>();
	let selected = $state<Guest>();
	let checkingIn = $state(false);
	let lastActivity = $state(Date.now());

	const IDLE_TIMEOUT_MS = 60_000;
	let checkInError = $state<string>();

	function getCheckInDate(guest: Guest): Temporal.Instant | null {
		if (!guest.event_tickets.length) return null;
		if (!guest.event_tickets[0].checked_in_at) return null;
		return Temporal.Instant.from(guest.event_tickets[0].checked_in_at);
	}

	const filteredGuests = $derived.by(() => {
		const q = query.trim().toLowerCase();
		const matches = q
			? guests.filter(
					(guest) =>
						guest.user_name?.toLowerCase().includes(q) || guest.user_email.toLowerCase().includes(q)
				)
			: guests;
		return matches;
	});

	/**
	 * Resolves to the most vivid color in the event's cover image, or the default if there's no
	 * cover or it can't be read in time (e.g. the CDN is slow or doesn't allow cross-origin reads).
	 * Never rejects, so a bad cover image can't stop the page from loading.
	 */
	async function loadEventColor(event: LumaEvent, signal: AbortSignal): Promise<string> {
		if (!event.cover_url) return DEFAULT_EVENT_COLOR;
		try {
			const { hex } = await getSalientColorFromUrl(
				event.cover_url,
				{},
				{ signal: AbortSignal.any([signal, AbortSignal.timeout(COVER_COLOR_TIMEOUT_MS)]) }
			);
			return hex;
		} catch (err) {
			if (!signal.aborted) console.warn("Couldn't read event cover color", err);
			return DEFAULT_EVENT_COLOR;
		}
	}

	// Re-runs when navigating between events, since it reads page.params.id.
	$effect(() => {
		const id = page.params.id;
		event = undefined;
		guests = [];
		loadError = undefined;
		eventColor = DEFAULT_EVENT_COLOR;
		if (!id) {
			loading = false;
			loadError = `"${page.params.id}" isn't a valid event ID.`;
			return;
		}

		// Ignore a slow response for an event we've already navigated away from, and stop
		// fetching its cover image.
		const controller = new AbortController();
		const { signal } = controller;
		loading = true;
		// The cover color is fetched as soon as the event arrives, in parallel with the guest list,
		// and the page stays in its loading state until both have settled.
		Promise.all([
			getEventNew(id).then(async (loadedEvent) => ({
				loadedEvent,
				color: await loadEventColor(loadedEvent, signal)
			})),
			listGuests(id)
		])
			.then(([{ loadedEvent, color }, loadedGuests]) => {
				if (signal.aborted) return;
				event = loadedEvent;
				eventColor = color;
				guests = loadedGuests;
			})
			.catch((err: Error) => {
				if (!signal.aborted) loadError = `Couldn't load the event: ${err.message}`;
			})
			.finally(() => {
				if (!signal.aborted) loading = false;
			});
		return () => controller.abort();
	});

	function openCheckIn(guest: Guest): void {
		selected = guest;
		checkInError = undefined;
		dialog?.showModal();
	}

	async function onsubmit(e: SubmitEvent): Promise<void> {
		e.preventDefault();
		if (!selected) return;
		const guest = selected;
		checkingIn = true;
		try {
			// The name tag only has room for a first name.
			const firstName = guest.user_first_name?.trim();
			if (!firstName) {
				return;
			}
			await enqueueNameTag(firstName);
			dialog?.close();
			// No host is set, so the portrait page won't claim anyone was notified.
			await goto(resolve('/portrait'), {
				state: { guest: guest.user_name ?? undefined },
				persistState: true
			});
		} catch (err) {
			checkInError = `Couldn't print your name tag: ${(err as Error).message}`;
		} finally {
			checkingIn = false;
		}
	}

	// After a minute without interaction, hand the kiosk back to the check-in page so the
	// next guest doesn't find someone else's search or check-in left open. Paused while
	// a check-in is in flight, since that navigates on its own.
	$effect(() => {
		void lastActivity;
		if (checkingIn) return;
		const timeout = setTimeout(() => void goto(resolve('/')), IDLE_TIMEOUT_MS);
		return () => clearTimeout(timeout);
	});

	function onActivity(): void {
		lastActivity = Date.now();
	}
</script>

<svelte:window
	onpointerdown={onActivity}
	onkeydown={onActivity}
	onmousemove={onActivity}
	oninput={onActivity}
/>

<!-- Full-width bar so the guest list scrolls behind it. The system info button (z-20) sits on top,
     vertically centred in the same h-14 strip. -->
<nav class="fixed inset-x-0 top-0 z-10 flex h-14 items-center bg-black/70 px-4 backdrop-blur-sm">
	<a href={resolve('/')} class="flex items-center gap-2 font-mono text-gray-400 hover:text-white">
		<svg
			viewBox="0 0 24 24"
			class="size-6"
			fill="none"
			stroke="currentColor"
			stroke-width="2"
			aria-hidden="true"
		>
			<path d="M15 18l-6-6 6-6" stroke-linecap="round" stroke-linejoin="round" />
		</svg>
		Back to check-in
	</a>
</nav>

<main class="m-auto flex min-h-dvh w-3xl flex-col gap-6 pt-20" style:--event-color={eventColor}>
	{#if loading}
		<p class="font-mono text-gray-400" role="status">Loading…</p>
	{:else if loadError}
		<p class="font-mono text-red-400" role="alert">{loadError}</p>
	{:else if event}
		<h1 class="font-mono text-6xl font-black text-(--event-color)">{event.name}</h1>

		<LabeledInput label="Find your name" type="search" bind:value={query} autocomplete="off">
			{#snippet start()}
				<svg
					viewBox="0 0 24 24"
					class="size-5 shrink-0"
					fill="none"
					stroke="currentColor"
					stroke-width="2"
					aria-hidden="true"
				>
					<circle cx="11" cy="11" r="7" />
					<path d="m20 20-3.5-3.5" stroke-linecap="round" />
				</svg>
			{/snippet}
		</LabeledInput>

		{#if filteredGuests.length}
			<table class="w-full font-mono">
				<thead class="sr-only">
					<tr>
						<th>Name</th>
						<th>Email</th>
					</tr>
				</thead>
				<tbody>
					{#each filteredGuests as guest (guest.id)}
						<tr
							class="border-b border-gray-800 hover:cursor-pointer"
							role="button"
							onclick={() => openCheckIn(guest)}
						>
							<td
								class={[
									'py-3 text-left text-lg',
									getCheckInDate(guest) ? 'text-white hover:text-(--event-color)' : 'text-gray-400'
								]}
							>
								{guest.user_name}
							</td>
							<td class="py-3 text-right text-gray-400">{guest.user_email ?? ''}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{:else}
			<p class="font-mono text-gray-400">
				{guests.length ? `No guests match "${query.trim()}".` : 'No guests are registered yet.'}
			</p>
		{/if}
	{/if}
</main>

<!-- Clicking the backdrop (the dialog element itself, outside its content) closes it. -->
<dialog
	bind:this={dialog}
	class="m-auto w-full max-w-lg border-4 border-double border-(--event-color) bg-black p-0 font-mono text-gray-400 backdrop:bg-black/70"
	style:--event-color={eventColor}
	onclick={(e) => e.target === dialog && !checkingIn && dialog.close()}
	oncancel={(e) => checkingIn && e.preventDefault()}
>
	{#if selected}
		<form class="flex flex-col gap-6 p-6" {onsubmit}>
			<header class="flex items-center justify-between">
				<h2 class="text-xl text-white">Check in</h2>
				<button
					type="button"
					class="cursor-pointer self-start text-gray-400 hover:text-white disabled:cursor-not-allowed"
					aria-label="Close"
					disabled={checkingIn}
					onclick={() => dialog?.close()}
				>
					✕
				</button>
			</header>
			<div>
				<p class="text-lg text-white">{selected.user_name}</p>
				{#if selected.user_email}
					<p>{selected.user_email}</p>
				{/if}
			</div>
			<Button
				type="submit"
				variant="primary"
				class="bg-(--event-color)"
				disabled={checkingIn || !getCheckInDate(selected)}
			>
				{checkingIn ? 'Checking in…' : 'Submit'}
			</Button>
			{#if checkInError}
				<p class="text-sm text-red-400" role="alert">{checkInError}</p>
			{/if}
			{#if !getCheckInDate(selected)}
				<p class="text-sm text-red-400" role="alert">Please check in a the front desk.</p>
			{/if}
		</form>
	{/if}
</dialog>
