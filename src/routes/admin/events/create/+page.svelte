<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import HostPicker from '#lib/components/HostPicker.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { parseGuestCsv } from '#lib/csv.ts';
	import {
		createEvent,
		listSlackUsers,
		type NewEventGuest,
		type ReceptionEvent,
		type SlackUser
	} from '#lib/receptionbot.ts';

	// Matches maxIconBytes on the server.
	const MAX_ICON_BYTES = 256 * 1024;

	let users = $state<SlackUser[]>([]);
	let usersError = $state<string>();

	let name = $state('');
	let startsAtLocal = $state('');
	let contact = $state<SlackUser>();
	let contactQuery = $state('');
	let isPublic = $state(true);
	let useColor = $state(false);
	let primaryColor = $state('#22c55e');
	let iconFile = $state<File>();
	let iconError = $state<string>();
	const iconPreviewUrl = $derived(iconFile && URL.createObjectURL(iconFile));

	let guests = $state<NewEventGuest[]>([]);
	let guestName = $state('');
	let guestEmail = $state('');
	let csvMessage = $state<string>();
	let csvError = $state<string>();

	let status = $state<'idle' | 'saving' | 'saved' | 'error'>('idle');
	let submitError = $state<string>();
	let created = $state<{ event: ReceptionEvent; guestCount: number }>();

	// Text left in the guest fields would otherwise be silently dropped on submit.
	const hasUnsavedGuest = $derived(!!guestName.trim() || !!guestEmail.trim());
	const canSubmit = $derived(
		!!name.trim() &&
			!!startsAtLocal &&
			!!contact &&
			!iconError &&
			!hasUnsavedGuest &&
			status !== 'saving'
	);

	$effect(() => {
		listSlackUsers()
			.then((result: SlackUser[]) => (users = result))
			.catch((err: Error) => (usersError = `Couldn't load the directory: ${err.message}`));
	});

	// Release the previous preview URL whenever the icon changes (and on unmount).
	$effect(() => {
		const url = iconPreviewUrl;
		return () => {
			if (url) URL.revokeObjectURL(url);
		};
	});

	function onIconChange(event: Event & { currentTarget: HTMLInputElement }): void {
		const file = event.currentTarget.files?.[0];
		iconError = undefined;
		iconFile = file;
		if (file && file.size > MAX_ICON_BYTES) {
			iconError = `Icons can be at most ${MAX_ICON_BYTES / 1024} KB; this one is ${Math.ceil(file.size / 1024)} KB.`;
		}
	}

	function clearIcon(): void {
		iconFile = undefined;
		iconError = undefined;
	}

	function readAsBase64(file: File): Promise<string> {
		return new Promise((resolve, reject) => {
			const reader = new FileReader();
			// The result is a data URL ("data:image/png;base64,..."); keep just the base64 payload.
			reader.onload = () => resolve((reader.result as string).split(',', 2)[1] ?? '');
			reader.onerror = () => reject(reader.error ?? new Error(`Couldn't read ${file.name}`));
			reader.readAsDataURL(file);
		});
	}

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

	function reset(): void {
		name = '';
		startsAtLocal = '';
		contact = undefined;
		contactQuery = '';
		isPublic = true;
		useColor = false;
		clearIcon();
		guests = [];
		guestName = '';
		guestEmail = '';
		csvMessage = undefined;
		csvError = undefined;
		status = 'idle';
		submitError = undefined;
		created = undefined;
	}

	async function onsubmit(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		if (!canSubmit || !contact) return;
		status = 'saving';
		submitError = undefined;
		try {
			const result = await createEvent({
				name: name.trim(),
				// datetime-local has no timezone; Date reads it as the browser's local time.
				starts_at: new Date(startsAtLocal).toISOString(),
				contact: contact.id,
				is_public: isPublic,
				primary_color: useColor ? primaryColor : null,
				icon: iconFile ? await readAsBase64(iconFile) : null,
				guests
			});
			created = { event: result.event, guestCount: result.guests.length };
			status = 'saved';
		} catch (err) {
			status = 'error';
			submitError = `Couldn't create the event: ${(err as Error).message}`;
		}
	}
</script>

<main class="m-auto flex w-3xl flex-col gap-10 py-10">
	<FlickerText text="New event" size="lg" />

	{#if status === 'saved' && created}
		<div class="flex flex-col gap-6" role="status">
			<p class="font-mono text-lg text-white">
				Created {created.event.name} with {created.guestCount} guest{created.guestCount === 1
					? ''
					: 's'}.
			</p>
			<Button variant="primary" onclick={reset}>Create another event</Button>
		</div>
	{:else}
		<form class="flex flex-col gap-10" {onsubmit}>
			<fieldset class="flex flex-col gap-6">
				<legend class="pb-6 font-mono text-xl text-white">Details</legend>
				<LabeledInput label="Event name" bind:value={name} required />
				<LabeledInput label="Starts at" type="datetime-local" bind:value={startsAtLocal} required />
				<HostPicker
					label="Point of contact"
					placeholder="Start typing a name"
					{users}
					bind:query={contactQuery}
					onselect={(user) => (contact = user)}
					disabled={!!usersError}
					helpText={usersError}
				/>
				<label class="flex items-center gap-3 font-mono text-gray-400">
					<input type="checkbox" bind:checked={isPublic} />
					Public event
				</label>
				<div class="flex items-center gap-3 font-mono text-gray-400">
					<label class="flex items-center gap-3">
						<input type="checkbox" bind:checked={useColor} />
						Primary color
					</label>
					<input
						type="color"
						bind:value={primaryColor}
						disabled={!useColor}
						aria-label="Primary color value"
						class="disabled:opacity-40"
					/>
				</div>
				<div class="flex flex-col gap-2 font-mono text-gray-400">
					<label class="flex flex-col gap-2">
						Icon (optional, up to {MAX_ICON_BYTES / 1024} KB)
						<input type="file" accept="image/*" onchange={onIconChange} />
					</label>
					{#if iconFile}
						<div class="flex items-center gap-4">
							{#if iconPreviewUrl && !iconError}
								<img src={iconPreviewUrl} alt="Icon preview" class="size-16 object-contain" />
							{/if}
							<Button type="button" variant="ghost" class="w-auto" onclick={clearIcon}>
								Remove icon
							</Button>
						</div>
					{/if}
					{#if iconError}
						<p class="text-sm text-red-400" role="alert">{iconError}</p>
					{/if}
				</div>
			</fieldset>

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
				<Button type="submit" variant="primary" disabled={!canSubmit}>
					{status === 'saving' ? 'Creating…' : 'Create event'}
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
	{/if}
</main>
