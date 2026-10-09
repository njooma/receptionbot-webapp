<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import HostPicker from '#lib/components/HostPicker.svelte';
	import LabeledInput from '#lib/components/LabeledInput.svelte';
	import { enqueueNameTag } from '#lib/drawbot.ts';
	import { listSlackUsers, notifyHost, type SlackUser } from '#lib/receptionbot.ts';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	let users = $state<SlackUser[]>([]);
	let usersError = $state<string>();
	let guestName = $state('');
	let host = $state<SlackUser>();
	let status = $state<'idle' | 'sending' | 'sent' | 'error'>('idle');
	let submitError = $state<string>();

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

<main class="m-auto grid min-h-dvh w-3xl grid-rows-[1fr_auto_1fr]">
	<!-- Equal 1fr rows above and below keep the heading and form centred on screen. -->
	<div class="row-start-2">
		<FlickerText text="Welcome" size="lg" />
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
					onselect={(user) => (host = user)}
					disabled={!!usersError}
					helpText={usersError}
				/>
				<Button
					type="submit"
					variant="primary"
					disabled={!host || !guestName.trim() || status === 'sending'}
				>
					{status === 'sending' ? 'Notifying…' : 'Let them know'}
				</Button>
				{#if submitError}
					<p class="font-mono text-sm text-red-400" role="alert">{submitError}</p>
				{/if}
			</form>
		{/if}
	</div>
	{#if status !== 'sent'}
		<a href={resolve('/portrait')} class="row-start-3 mb-4 self-end">
			<Button variant="outline">Draw a portrait</Button>
		</a>
	{/if}
</main>
