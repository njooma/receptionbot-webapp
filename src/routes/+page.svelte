<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import HostPicker from '#lib/components/HostPicker.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { enqueueNameTag } from '#lib/drawbot.ts';
	import {
		listSlackUsers,
		listTodaysEvents,
		notifyHost,
		type ReceptionEvent,
		type SlackUser
	} from '#lib/receptionbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	let events = $state<ReceptionEvent[]>([]);
	let eventsError = $state<string>();
	let users = $state<SlackUser[]>([]);
	let usersError = $state<string>();
	let guestName = $state('');
	let host = $state<SlackUser>();
	let status = $state<'idle' | 'sending' | 'sent' | 'error'>('idle');
	let submitError = $state<string>();
	let hostQuery = $state('');
	let lastActivity = $state(Date.now());

	const IDLE_TIMEOUT_MS = 60_000;
	const SETUP_REMINDER_TIMEOUT_MS = 5 * 60_000;
	const EVENTS_POLL_INTERVAL_MS = 5 * 60_000;

	let setupReminder = $state<HTMLDialogElement>();
	let setupReminderOpen = $state(false);
	const hasInput = $derived(!!guestName || !!hostQuery || !!host);
	const hasEvents = $derived(events.length > 0);
	let _showCheckinToggle = $state(false);
	const showCheckinForm = $derived(!hasEvents || _showCheckinToggle);

	// Once anything has been entered, clear the form after a minute without
	// interaction so a half-finished check-in isn't left for the next guest.
	$effect(() => {
		void lastActivity;
		if (!hasInput || status === 'sending') return;
		const timeout = setTimeout(clearForm, IDLE_TIMEOUT_MS);
		return () => clearTimeout(timeout);
	});

	// After five minutes without interaction, remind staff to reset the drawing
	// station. The timer restarts on any activity and is paused while the
	// reminder is showing, so it reappears five minutes after being dismissed.
	$effect(() => {
		void lastActivity;
		if (setupReminderOpen) return;
		const timeout = setTimeout(showSetupReminder, SETUP_REMINDER_TIMEOUT_MS);
		return () => clearTimeout(timeout);
	});

	function showSetupReminder(): void {
		setupReminder?.showModal();
		setupReminderOpen = true;
	}

	function clearForm(): void {
		guestName = '';
		hostQuery = '';
		host = undefined;
		status = 'idle';
		submitError = undefined;
		// Dismiss any on-screen keyboard left open by a focused input.
		if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
	}

	function onActivity(): void {
		lastActivity = Date.now();
	}

	// Poll so events created or edited during the day (and the rollover to the
	// next day) show up without reloading the kiosk. The interval only runs while
	// this page is mounted, and polls are skipped (and results discarded) while
	// anything is typed so the layout doesn't change under a guest.
	$effect(() => {
		function loadEvents(force = false): void {
			if (!force && hasInput) return;
			listTodaysEvents({ isPublic: true })
				.then((result: ReceptionEvent[]) => {
					if (!force && hasInput) return;
					events = result;
					eventsError = undefined;
				})
				.catch((err: Error) => {
					if (!force && hasInput) return;
					eventsError = `Couldn't load events: ${err.message}`;
				});
		}
		loadEvents(true);
		const interval = setInterval(loadEvents, EVENTS_POLL_INTERVAL_MS);
		return () => clearInterval(interval);
	});

	$effect(() => {
		listSlackUsers()
			.then((result: SlackUser[]) => (users = result))
			.catch((err: Error) => (usersError = `Couldn't load the directory: ${err.message}`));
	});

	async function onsubmit(event: SubmitEvent) {
		event.preventDefault();
		if (!host || !guestName.trim()) return;
		status = 'sending';
		submitError = undefined;
		try {
			await notifyHost(host.id, guestName.trim());
			await enqueueNameTag(guestName);
			status = 'sent';
			await goto(resolve('/portrait'), {
				state: { guest: guestName, host: host.real_name || host.name },
				persistState: true
			});
		} catch (err) {
			status = 'error';
			submitError = `Couldn't notify your host: ${(err as Error).message}`;
		}
	}
</script>

<svelte:window
	onpointerdown={onActivity}
	onkeydown={onActivity}
	onmousemove={onActivity}
	oninput={onActivity}
/>

<main class="m-auto grid min-h-dvh w-3xl grid-rows-[1fr_auto_1fr]">
	{#if events.length || eventsError}
		<section class="pt-6">
			{#if hasEvents}
				<FlickerText text="Choose your event" size="lg" />
			{/if}
			{#if eventsError}
				<p role="alert">{eventsError}</p>
			{:else}
				<ul class="mt-6 flex flex-row flex-wrap gap-4">
					{#each events as event (event.id)}
						<li style:--event-color={event.primary_color ?? 'var(--color-green-500)'}>
							<a href={resolve('/event/[id]', { id: String(event.id) })} class="block">
								{#if event.icon}
									<img
										src="data:image/jpeg;base64,{event.icon}"
										alt={event.name}
										class="aspect-square w-45.25 object-cover"
									/>
								{:else}
									<div
										class="event-tile flex aspect-square w-45.25 flex-col justify-center bg-linear-to-br from-(--event-color) to-(--event-color-to) p-2 text-(--event-text-color)"
									>
										<p class="font-mono text-2xl">{event.name}</p>
									</div>
								{/if}
								<Button variant="outline" class="border-t-0">Check In</Button>
							</a>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	{/if}
	<div class="row-start-2">
		{#if showCheckinForm}
			{#if hasEvents}
				<h1 class="font-mono text-2xl text-green-500">Welcome</h1>
			{:else}
				<FlickerText text="Welcome" size="lg" />
			{/if}
			{#if status === 'sent'}
				<p class="pt-6 font-mono text-lg text-white" role="status">
					Thanks, {guestName.trim()}! We've let {host?.real_name || host?.name} know you're here.
				</p>
			{:else}
				<form class="flex flex-col gap-6 pt-6" {onsubmit}>
					<LabeledInput label="Your name" bind:value={guestName} required />
					<HostPicker
						label="Who are you here to see?"
						placeholder="Start typing a name"
						{users}
						bind:query={hostQuery}
						onselect={(user) => (host = user)}
						disabled={!!usersError}
						helpText={usersError}
					/>
					<Button
						type="submit"
						variant="primary"
						disabled={!host || !guestName.trim() || status === 'sending'}
					>
						{status === 'sending' ? 'Checking in…' : 'Check in'}
					</Button>
					{#if submitError}
						<p class="font-mono text-sm text-red-400" role="alert">{submitError}</p>
					{/if}
				</form>
			{/if}
		{/if}
	</div>
	{#if status !== 'sent'}
		<div class="row-start-3 mb-4 flex flex-row gap-4 self-end">
			{#if hasEvents}
				<Button
					class="w-full"
					variant="secondary"
					onclick={() => (_showCheckinToggle = true)}
					disabled={showCheckinForm}
				>
					Guest Check In
				</Button>
			{/if}
			<a class="w-full" href={resolve('/portrait')}>
				<Button variant="outline">Draw a portrait</Button>
			</a>
		</div>
	{/if}
</main>

<dialog
	bind:this={setupReminder}
	class="m-auto w-full max-w-lg border-4 border-double border-green-500 bg-black p-0 font-mono text-gray-300 backdrop:bg-black/70"
	onclose={() => {
		setupReminderOpen = false;
		onActivity();
	}}
>
	<div class="flex flex-col gap-6 p-6">
		<p class="text-lg text-white" role="alert">
			Please ensure the nametag and portrait card are in the correct spots, and that the pen is
			uncapped.
		</p>
		<Button variant="primary" onclick={() => setupReminder?.close()}>OK</Button>
	</div>
</dialog>

<style>
	.event-tile {
		/* Black or white, whichever contrasts more with --event-color. Picks
		   white when the WCAG relative luminance is below 0.179, the point where
		   both options give equal contrast, so text always gets at least 4.5:1. */
		--event-text-color: color(
			from var(--event-color) srgb-linear
				clamp(0, (0.179 - (0.2126 * r + 0.7152 * g + 0.0722 * b)) * 1000000, 1)
				clamp(0, (0.179 - (0.2126 * r + 0.7152 * g + 0.0722 * b)) * 1000000, 1)
				clamp(0, (0.179 - (0.2126 * r + 0.7152 * g + 0.0722 * b)) * 1000000, 1)
		);
		/* The opposite of the text color: white behind black text, black behind white text. */
		--event-shade: color(
			from var(--event-color) srgb-linear
				clamp(0, (0.2126 * r + 0.7152 * g + 0.0722 * b - 0.179) * 1000000, 1)
				clamp(0, (0.2126 * r + 0.7152 * g + 0.0722 * b - 0.179) * 1000000, 1)
				clamp(0, (0.2126 * r + 0.7152 * g + 0.0722 * b - 0.179) * 1000000, 1)
		);
		/* Analogous hue 30° around the wheel, nudged slightly away from the text
		   color so the hue shift can't reduce contrast at that end of the gradient. */
		--event-color-to: color-mix(
			in oklch,
			oklch(from var(--event-color) l c calc(h + 30)),
			var(--event-shade) 10%
		);
	}
</style>
