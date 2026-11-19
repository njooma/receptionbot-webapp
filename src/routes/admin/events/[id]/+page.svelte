<script lang="ts">
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import {
		getEvent,
		getEventGuests,
		type EventGuest,
		type ReceptionEvent
	} from '#lib/receptionbot.ts';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	let event = $state<ReceptionEvent>();
	let guests = $state<EventGuest[]>([]);
	let loading = $state(true);
	let loadError = $state<string>();

	let query = $state('');
	let dialog = $state<HTMLDialogElement>();
	let selected = $state<EventGuest>();

	function openGuest(guest: EventGuest): void {
		selected = guest;
		dialog?.showModal();
	}

	function formatExtraValue(value: unknown): string {
		if (value === null || value === undefined) return '—';
		return typeof value === 'object' ? JSON.stringify(value) : String(value);
	}

	const filteredGuests = $derived.by(() => {
		const q = query.trim().toLowerCase();
		const matches = q
			? guests.filter(
					(guest) => guest.name.toLowerCase().includes(q) || guest.email?.toLowerCase().includes(q)
				)
			: guests;
		return matches;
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

		<LabeledInput label="Search" type="search" bind:value={query} autocomplete="off">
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
				<thead>
					<tr>
						<th class="text-left text-(--event-color)">Guest</th>
						<th class="text-right text-(--event-color)">Checked-In At</th>
					</tr>
				</thead>
				<tbody>
					{#each filteredGuests as guest (guest.id)}
						<tr
							class="border-b border-gray-800 hover:cursor-pointer"
							role="button"
							onclick={() => openGuest(guest)}
						>
							<td class="flex flex-col py-3 text-left text-lg">
								<span>{guest.name}</span>
								<small class="text-gray-400">{guest.email}</small>
							</td>
							<td
								class={[
									'py-3 text-right',
									guest.checked_in_at ? 'text-green-500' : 'text-gray-400'
								]}>{guest.checked_in_at ?? 'Not checked in'}</td
							>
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
	onclick={(e) => e.target === dialog && dialog.close()}
>
	{#if selected}
		<div class="flex flex-col gap-6 p-6">
			<header class="flex items-center justify-between">
				<h2 class="text-xl text-white">Guest</h2>
				<button
					type="button"
					class="cursor-pointer self-start text-gray-400 hover:text-white"
					aria-label="Close"
					onclick={() => dialog?.close()}>✕</button
				>
			</header>
			<dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
				<dt>Name</dt>
				<dd class="text-white">{selected.name}</dd>
				<dt>Email</dt>
				<dd class="text-white">{selected.email ?? '—'}</dd>
				<dt>Checked in</dt>
				<dd class={selected.checked_in_at ? 'text-green-500' : 'text-gray-400'}>
					{#if selected.checked_in_at}
						<time datetime={selected.checked_in_at}>
							{new Date(selected.checked_in_at).toLocaleString()}
						</time>
					{:else}
						Not checked in
					{/if}
				</dd>
			</dl>
			{#if selected.extra && Object.keys(selected.extra).length}
				<section class="flex flex-col gap-2 border-t border-gray-800 pt-4">
					<h3 class="text-(--event-color)">Extra</h3>
					<dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
						{#each Object.entries(selected.extra) as [key, value] (key)}
							<dt>{key}</dt>
							<dd class="wrap-break-word text-white">{formatExtraValue(value)}</dd>
						{/each}
					</dl>
				</section>
			{/if}
		</div>
	{/if}
</dialog>
