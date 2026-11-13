<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { enqueueNameTag } from '#lib/drawbot.ts';
	import {
		checkInGuest,
		getEvent,
		getEventGuests,
		type EventGuest,
		type ReceptionEvent
	} from '#lib/receptionbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	let event = $state<ReceptionEvent>();
	let guests = $state<EventGuest[]>([]);
	let loading = $state(true);
	let loadError = $state<string>();

	let query = $state('');
	let dialog = $state<HTMLDialogElement>();
	let selected = $state<EventGuest>();
	let checkingIn = $state(false);
	let lastActivity = $state(Date.now());

	const IDLE_TIMEOUT_MS = 60_000;
	let checkInError = $state<string>();

	const filteredGuests = $derived.by(() => {
		const q = query.trim().toLowerCase();
		const matches = q
			? guests.filter(
					(guest) => guest.name.toLowerCase().includes(q) || guest.email?.toLowerCase().includes(q)
				)
			: guests;
		// Checked-in guests go last; the sort is stable, so each group keeps the server's name order.
		return matches.toSorted((a, b) => Number(!!a.checked_in_at) - Number(!!b.checked_in_at));
	});

	// Re-runs when navigating between events, since it reads page.params.id.
	$effect(() => {
		const id = Number(page.params.id);
		event = undefined;
		guests = [];
		loadError = undefined;
		if (!Number.isInteger(id)) {
			loading = false;
			loadError = `"${page.params.id}" isn't a valid event ID.`;
			return;
		}

		// Ignore a slow response for an event we've already navigated away from.
		let cancelled = false;
		loading = true;
		Promise.all([getEvent(id), getEventGuests(id)])
			.then(([loadedEvent, loadedGuests]) => {
				if (cancelled) return;
				event = loadedEvent;
				guests = loadedGuests;
			})
			.catch((err: Error) => {
				if (!cancelled) loadError = `Couldn't load the event: ${err.message}`;
			})
			.finally(() => {
				if (!cancelled) loading = false;
			});
		return () => {
			cancelled = true;
		};
	});

	function openCheckIn(guest: EventGuest): void {
		selected = guest;
		checkInError = undefined;
		dialog?.showModal();
	}

	async function onsubmit(e: SubmitEvent): Promise<void> {
		e.preventDefault();
		if (!selected) return;
		const guest = selected;
		checkingIn = true;
		checkInError = undefined;
		try {
			// Check in first: it's idempotent, so if printing then fails, retrying is safe.
			await checkInGuest(guest.id);
		} catch (err) {
			checkInError = `Couldn't check you in: ${(err as Error).message}`;
			checkingIn = false;
			return;
		}
		try {
			// The name tag only has room for a first name.
			await enqueueNameTag(guest.name.trim().split(/\s+/)[0]);
			dialog?.close();
			// No host is set, so the portrait page won't claim anyone was notified.
			await goto(resolve('/portrait'), { state: { guest: guest.name }, persistState: true });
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

<main
	class="m-auto flex min-h-dvh w-3xl flex-col gap-6 pt-20"
	style:--event-color={event?.primary_color ?? 'var(--color-green-500)'}
>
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
						<!-- The button's ::after overlay stretches over the row, making the whole row clickable. -->
						<tr class="relative border-b border-gray-800">
							<td class="py-3">
								<button
									type="button"
									class={[
										'cursor-pointer text-left text-lg after:absolute after:inset-0',
										guest.checked_in_at ? 'text-gray-400' : 'text-white hover:text-(--event-color)'
									]}
									onclick={() => openCheckIn(guest)}
								>
									{guest.name}
								</button>
							</td>
							<td class="py-3 text-right text-gray-400">{guest.email ?? ''}</td>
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
	style:--event-color={event?.primary_color ?? 'var(--color-green-500)'}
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
					onclick={() => dialog?.close()}>✕</button
				>
			</header>
			<div>
				<p class="text-lg text-white">{selected.name}</p>
				{#if selected.email}
					<p>{selected.email}</p>
				{/if}
			</div>
			<Button type="submit" variant="primary" class="bg-(--event-color)" disabled={checkingIn}>
				{checkingIn ? 'Checking in…' : 'Submit'}
			</Button>
			{#if checkInError}
				<p class="text-sm text-red-400" role="alert">{checkInError}</p>
			{/if}
		</form>
	{/if}
</dialog>
