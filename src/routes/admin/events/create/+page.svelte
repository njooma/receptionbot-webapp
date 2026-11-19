<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import EventDetailsFieldset from '#lib/components/EventDetailsFieldset.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { confirmBeforeLeaving } from '#lib/confirmLeave.ts';
	import { parseGuestCsv } from '#lib/csv.ts';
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
	let csvMessage = $state<string>();
	let csvError = $state<string>();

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

	async function onCsvChange(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
		const input = event.currentTarget;
		const file = input.files?.[0];
		// Reset so choosing the same file again still fires a change event.
		input.value = '';
		if (!file) return;
		csvMessage = undefined;
		csvError = undefined;
		try {
			const { guests: parsed, skippedRows } = parseGuestCsv(await file.text());
			guests = [...guests, ...parsed];
			csvMessage = `Added ${parsed.length} guest${parsed.length === 1 ? '' : 's'} from ${file.name}.`;
			if (skippedRows.length) {
				csvMessage += ` Skipped row${skippedRows.length === 1 ? '' : 's'} ${skippedRows.join(', ')} with no name.`;
			}
		} catch (err) {
			csvError = `Couldn't read ${file.name}: ${(err as Error).message}`;
		}
	}

	function addGuest(): void {
		if (!guestName.trim()) return;
		guests = [...guests, { name: guestName.trim(), email: guestEmail.trim() || null }];
		guestName = '';
		guestEmail = '';
	}

	// Enter in the guest fields adds the guest rather than submitting the whole event.
	function onGuestKeydown(event: KeyboardEvent): void {
		if (event.key === 'Enter') {
			event.preventDefault();
			addGuest();
		}
	}

	function removeGuest(index: number): void {
		guests = guests.filter((_, i) => i !== index);
	}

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

		<fieldset class="flex flex-col gap-6">
			<legend class="pb-6 font-mono text-xl text-white">Guests</legend>
			<div class="flex flex-col gap-2 font-mono text-gray-400">
				<label class="flex flex-col gap-2">
					Upload a CSV with Name and Email columns
					<input type="file" accept=".csv,text/csv" onchange={onCsvChange} />
				</label>
				{#if csvMessage}
					<p class="text-sm text-gray-400" role="status">{csvMessage}</p>
				{/if}
				{#if csvError}
					<p class="text-sm text-red-400" role="alert">{csvError}</p>
				{/if}
			</div>

			<div class="grid grid-cols-[1fr_1fr_auto] items-end gap-4">
				<LabeledInput label="Guest name" bind:value={guestName} onkeydown={onGuestKeydown} />
				<LabeledInput
					label="Email (optional)"
					type="email"
					bind:value={guestEmail}
					onkeydown={onGuestKeydown}
				/>
				<Button type="button" class="w-auto" disabled={!guestName.trim()} onclick={addGuest}>
					Add guest
				</Button>
			</div>

			{#if guests.length}
				<table class="w-full font-mono text-gray-400">
					<caption class="pb-2 text-left text-gray-400">
						{guests.length} guest{guests.length === 1 ? '' : 's'}
					</caption>
					<thead class="text-left text-gray-400">
						<tr>
							<th class="py-2">Name</th>
							<th class="py-2">Email</th>
							<th><span class="sr-only">Actions</span></th>
						</tr>
					</thead>
					<tbody>
						{#each guests as guest, i (i)}
							<tr class="border-t border-gray-800">
								<td class="py-2">{guest.name}</td>
								<td class="py-2">{guest.email ?? ''}</td>
								<td class="py-2 text-right">
									<Button
										type="button"
										variant="ghost"
										class="w-auto"
										onclick={() => removeGuest(i)}
									>
										Remove
									</Button>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</fieldset>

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
