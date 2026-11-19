<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { parseGuestCsv } from '#lib/csv.ts';
	import type { EventGuest, NewEventGuest } from '#lib/receptionbot.ts';

	interface Props {
		/** Guests to add. */
		guests: NewEventGuest[];
		/** Text in the name field that hasn't been added yet, so the page can block submitting it. */
		pendingName: string;
		pendingEmail: string;
		/** Guests already saved on the event, which can be marked for removal. */
		existingGuests?: EventGuest[];
		/** IDs of existing guests marked for removal. */
		removedIds?: number[];
	}

	let {
		guests = $bindable(),
		pendingName = $bindable(),
		pendingEmail = $bindable(),
		existingGuests = [],
		removedIds = $bindable([])
	}: Props = $props();

	let csvMessage = $state<string>();
	let csvError = $state<string>();

	const remainingCount = $derived(existingGuests.length - removedIds.length + guests.length);
	const summary = $derived.by(() => {
		const parts = [];
		if (existingGuests.length && guests.length) parts.push(`${guests.length} new`);
		if (removedIds.length) parts.push(`${removedIds.length} to remove`);
		const total = `${remainingCount} guest${remainingCount === 1 ? '' : 's'}`;
		return parts.length ? `${total} (${parts.join(', ')})` : total;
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
		if (!pendingName.trim()) return;
		guests = [...guests, { name: pendingName.trim(), email: pendingEmail.trim() || null }];
		pendingName = '';
		pendingEmail = '';
	}

	// Enter in the guest fields adds the guest rather than submitting the whole form.
	function onGuestKeydown(event: KeyboardEvent): void {
		if (event.key === 'Enter') {
			event.preventDefault();
			addGuest();
		}
	}

	function removeNewGuest(index: number): void {
		guests = guests.filter((_, i) => i !== index);
	}

	function toggleRemoved(id: number): void {
		removedIds = removedIds.includes(id)
			? removedIds.filter((removed) => removed !== id)
			: [...removedIds, id];
	}
</script>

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
		<LabeledInput label="Guest name" bind:value={pendingName} onkeydown={onGuestKeydown} />
		<LabeledInput
			label="Email (optional)"
			type="email"
			bind:value={pendingEmail}
			onkeydown={onGuestKeydown}
		/>
		<Button type="button" class="w-auto" disabled={!pendingName.trim()} onclick={addGuest}>
			Add guest
		</Button>
	</div>

	{#if existingGuests.length || guests.length}
		<table class="w-full font-mono text-gray-400">
			<caption class="pb-2 text-left text-gray-400">{summary}</caption>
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
						<td class="py-2">
							{guest.name}
							{#if existingGuests.length}
								<small class="text-(--event-color)">new</small>
							{/if}
						</td>
						<td class="py-2">{guest.email ?? ''}</td>
						<td class="py-2 text-right">
							<Button
								type="button"
								variant="ghost"
								class="w-auto"
								onclick={() => removeNewGuest(i)}
							>
								Remove
							</Button>
						</td>
					</tr>
				{/each}
				{#each existingGuests as guest (guest.id)}
					{@const removed = removedIds.includes(guest.id)}
					<tr class="border-t border-gray-800">
						<td class={['py-2', removed && 'text-gray-600 line-through']}>{guest.name}</td>
						<td class={['py-2', removed && 'text-gray-600 line-through']}>{guest.email ?? ''}</td>
						<td class="py-2 text-right">
							<Button
								type="button"
								variant="ghost"
								class="w-auto"
								onclick={() => toggleRemoved(guest.id)}
							>
								{removed ? 'Undo' : 'Remove'}
							</Button>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}
</fieldset>
