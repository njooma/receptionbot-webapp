<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import EventDetailsFieldset from '#lib/components/EventDetailsFieldset.svelte';
	import GuestsFieldset from '#lib/components/GuestsFieldset.svelte';
	import { confirmBeforeLeaving } from '#lib/confirmLeave.ts';
	import {
		draftChanged,
		draftColor,
		draftFromEvent,
		draftToEvent,
		isDraftComplete,
		type EventDetailsDraft
	} from '#lib/eventDetails.ts';
	import {
		getEvent,
		getEventGuests,
		listSlackUsers,
		updateEvent,
		type EventGuest,
		type NewEventGuest,
		type SlackUser
	} from '#lib/receptionbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	let users = $state<SlackUser[]>([]);
	let usersError = $state<string>();
	let draft = $state<EventDetailsDraft>();
	// The draft as loaded, to tell whether anything has been edited. Not reactive: only read on navigation.
	let initialDraft: EventDetailsDraft | undefined;
	// Set once saved, so returning to the event doesn't ask to discard changes.
	let saved = false;
	let loading = $state(true);
	let loadError = $state<string>();

	let existingGuests = $state<EventGuest[]>([]);
	let newGuests = $state<NewEventGuest[]>([]);
	let removedGuestIds = $state<number[]>([]);
	let guestName = $state('');
	let guestEmail = $state('');

	let saving = $state(false);
	let submitError = $state<string>();

	// Text left in the guest fields would otherwise be silently dropped on save.
	const hasUnsavedGuest = $derived(!!guestName.trim() || !!guestEmail.trim());
	const canSubmit = $derived(!!draft && isDraftComplete(draft) && !hasUnsavedGuest && !saving);

	confirmBeforeLeaving(
		() =>
			!saved &&
			((!!draft && !!initialDraft && draftChanged(draft, initialDraft)) ||
				newGuests.length > 0 ||
				removedGuestIds.length > 0 ||
				hasUnsavedGuest)
	);

	const eventId = $derived(Number(page.params.id));
	const eventHref = $derived(resolve('/admin/events/[id]', { id: page.params.id ?? '' }));

	// Re-runs when navigating between events, since it reads page.params.id.
	$effect(() => {
		const id = eventId;
		draft = undefined;
		initialDraft = undefined;
		saved = false;
		existingGuests = [];
		newGuests = [];
		removedGuestIds = [];
		guestName = '';
		guestEmail = '';
		loadError = undefined;
		usersError = undefined;
		if (!Number.isInteger(id)) {
			loading = false;
			loadError = `"${page.params.id}" isn't a valid event ID.`;
			return;
		}

		// Ignore a slow response for an event we've already navigated away from.
		let cancelled = false;
		loading = true;
		// The directory is only needed to show the contact's name, so a failure there shouldn't
		// block editing; the picker falls back to the contact's Slack ID.
		const loadUsers = listSlackUsers().catch((err: Error) => {
			if (!cancelled) usersError = `Couldn't load the directory: ${err.message}`;
			return [];
		});
		Promise.all([getEvent(id), getEventGuests(id), loadUsers])
			.then(([event, loadedGuests, loadedUsers]) => {
				if (cancelled) return;
				users = loadedUsers;
				existingGuests = loadedGuests;
				// Built twice so the snapshot isn't the same object the form edits.
				initialDraft = draftFromEvent(event, loadedUsers);
				draft = draftFromEvent(event, loadedUsers);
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

	async function onsubmit(e: SubmitEvent): Promise<void> {
		e.preventDefault();
		if (!draft || !canSubmit) return;
		saving = true;
		submitError = undefined;
		try {
			await updateEvent(eventId, await draftToEvent(draft), {
				add: newGuests,
				removeIds: removedGuestIds
			});
			saved = true;
			await goto(eventHref);
		} catch (err) {
			submitError = `Couldn't save the event: ${(err as Error).message}`;
		} finally {
			saving = false;
		}
	}
</script>

<nav class="fixed inset-x-0 top-0 z-10 flex h-14 items-center bg-black/70 px-4 backdrop-blur-sm">
	<a href={eventHref} class="flex items-center gap-2 font-mono text-gray-400 hover:text-white">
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
		Back to Event
	</a>
</nav>

<main class="m-auto flex w-3xl flex-col gap-10 pt-20 pb-10" style:--event-color={draftColor(draft)}>
	<h1 class="font-mono text-4xl text-(--event-color)">Edit event</h1>

	{#if loading}
		<p class="font-mono text-gray-400" role="status">Loading…</p>
	{:else if loadError}
		<p class="font-mono text-red-400" role="alert">{loadError}</p>
	{:else if draft}
		<form class="flex flex-col gap-10" {onsubmit}>
			<EventDetailsFieldset bind:draft {users} {usersError} />
			<GuestsFieldset
				bind:guests={newGuests}
				bind:pendingName={guestName}
				bind:pendingEmail={guestEmail}
				bind:removedIds={removedGuestIds}
				{existingGuests}
			/>

			<div class="flex flex-col gap-4">
				<Button type="submit" variant="primary" class="bg-(--event-color)" disabled={!canSubmit}>
					{saving ? 'Saving…' : 'Save changes'}
				</Button>
				{#if hasUnsavedGuest}
					<p class="font-mono text-sm text-gray-400" role="status">
						Add or clear the guest you've started typing before saving.
					</p>
				{/if}
				{#if submitError}
					<p class="font-mono text-sm text-red-400" role="alert">{submitError}</p>
				{/if}
			</div>
		</form>
	{/if}
</main>
