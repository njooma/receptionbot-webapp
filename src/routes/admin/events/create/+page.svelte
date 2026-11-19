<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import EventDetailsFieldset from '#lib/components/EventDetailsFieldset.svelte';
	import GuestsFieldset from '#lib/components/GuestsFieldset.svelte';
	import { confirmBeforeLeaving } from '#lib/confirmLeave.ts';
	import {
		draftChanged,
		draftColor,
		draftToEvent,
		emptyDraft,
		isDraftComplete
	} from '#lib/eventDetails.ts';
	import {
		createEvent,
		listSlackUsers,
		type NewEventGuest,
		type SlackUser
	} from '#lib/receptionbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	let users = $state<SlackUser[]>([]);
	let usersError = $state<string>();

	let draft = $state(emptyDraft());

	let guests = $state<NewEventGuest[]>([]);
	let guestName = $state('');
	let guestEmail = $state('');

	let saving = $state(false);
	let submitError = $state<string>();
	// Set once the event is created, so heading to its page doesn't ask to discard changes.
	let created = false;

	// Text left in the guest fields would otherwise be silently dropped on submit.
	const hasUnsavedGuest = $derived(!!guestName.trim() || !!guestEmail.trim());
	const canSubmit = $derived(isDraftComplete(draft) && !hasUnsavedGuest && !saving);

	confirmBeforeLeaving(
		() => !created && (draftChanged(draft, emptyDraft()) || guests.length > 0 || hasUnsavedGuest)
	);

	$effect(() => {
		listSlackUsers()
			.then((result: SlackUser[]) => (users = result))
			.catch((err: Error) => (usersError = `Couldn't load the directory: ${err.message}`));
	});

	async function onsubmit(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		if (!canSubmit) return;
		saving = true;
		submitError = undefined;
		let eventId: number;
		try {
			const result = await createEvent({ ...(await draftToEvent(draft)), guests });
			eventId = result.event.id;
		} catch (err) {
			submitError = `Couldn't create the event: ${(err as Error).message}`;
			saving = false;
			return;
		}
		created = true;
		// Stays "saving" through navigation so the button can't create a duplicate.
		await goto(resolve('/admin/events/[id]', { id: String(eventId) }));
	}
</script>

<nav class="fixed inset-x-0 top-0 z-10 flex h-14 items-center bg-black/70 px-4 backdrop-blur-sm">
	<a
		href={resolve('/admin/events')}
		class="flex items-center gap-2 font-mono text-gray-400 hover:text-white"
	>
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
		Back to Events
	</a>
</nav>

<main class="m-auto flex w-3xl flex-col gap-10 pt-20 pb-10" style:--event-color={draftColor(draft)}>
	<h1 class="font-mono text-4xl text-(--event-color)">New event</h1>

	<form class="flex flex-col gap-10" {onsubmit}>
		<EventDetailsFieldset bind:draft {users} {usersError} />

		<GuestsFieldset bind:guests bind:pendingName={guestName} bind:pendingEmail={guestEmail} />

		<div class="flex flex-col gap-4">
			<Button type="submit" variant="primary" class="bg-(--event-color)" disabled={!canSubmit}>
				{saving ? 'Creating…' : 'Create event'}
			</Button>
			{#if hasUnsavedGuest}
				<p class="font-mono text-sm text-gray-400" role="status">
					Add or clear the guest you've started typing before creating the event.
				</p>
			{/if}
			{#if submitError}
				<p class="font-mono text-sm text-red-400" role="alert">{submitError}</p>
			{/if}
		</div>
	</form>
</main>
