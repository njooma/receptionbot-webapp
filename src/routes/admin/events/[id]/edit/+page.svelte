<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import EventDetailsFieldset from '#lib/components/EventDetailsFieldset.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import {
		draftFromEvent,
		draftToEvent,
		isDraftComplete,
		type EventDetailsDraft
	} from '#lib/eventDetails.ts';
	import { getEvent, listSlackUsers, updateEvent, type SlackUser } from '#lib/receptionbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	let users = $state<SlackUser[]>([]);
	let usersError = $state<string>();
	let draft = $state<EventDetailsDraft>();
	let loading = $state(true);
	let loadError = $state<string>();

	let saving = $state(false);
	let submitError = $state<string>();
	const canSubmit = $derived(!!draft && isDraftComplete(draft) && !saving);

	const eventId = $derived(Number(page.params.id));
	const eventHref = $derived(resolve('/admin/events/[id]', { id: page.params.id ?? '' }));

	// Re-runs when navigating between events, since it reads page.params.id.
	$effect(() => {
		const id = eventId;
		draft = undefined;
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
		Promise.all([getEvent(id), loadUsers])
			.then(([event, loadedUsers]) => {
				if (cancelled) return;
				users = loadedUsers;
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
			await updateEvent(eventId, await draftToEvent(draft));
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

<main class="m-auto flex w-3xl flex-col gap-10 pt-20 pb-10">
	<FlickerText text="Edit event" size="lg" />

	{#if loading}
		<p class="font-mono text-gray-400" role="status">Loading…</p>
	{:else if loadError}
		<p class="font-mono text-red-400" role="alert">{loadError}</p>
	{:else if draft}
		<form class="flex flex-col gap-10" {onsubmit}>
			<EventDetailsFieldset bind:draft {users} {usersError} />

			<div class="flex flex-col gap-4">
				<Button type="submit" variant="primary" disabled={!canSubmit}>
					{saving ? 'Saving…' : 'Save changes'}
				</Button>
				{#if submitError}
					<p class="font-mono text-sm text-red-400" role="alert">{submitError}</p>
				{/if}
			</div>
		</form>
	{/if}
</main>
