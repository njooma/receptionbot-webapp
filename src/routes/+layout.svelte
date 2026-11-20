<script lang="ts">
	import favicon from '#lib/assets/favicon.svg';
	import Button from '#lib/components/Button.svelte';
	import FlickerText from '#lib/components/FlickerText.svelte';
	import InfoModal from '#lib/components/InfoModal.svelte';
	import PauseBanner from '#lib/components/PauseBanner.svelte';
	import { getMachine } from '#lib/machine.ts';
	import { pollQueue } from '#lib/queueState.svelte.ts';
	import { MachineConnectionEvent } from '@viamrobotics/sdk';
	import type { LayoutProps } from './$types';
	import './layout.css';

	let { children }: LayoutProps = $props();

	let machineStatus = $state(MachineConnectionEvent.CONNECTING);
	let listening = false;

	$effect(() => {
		void connect();
	});

	// Keep the queue's status fresh while connected, for the pause banner and the info modal.
	$effect(() => {
		if (machineStatus !== MachineConnectionEvent.CONNECTED) return;
		return pollQueue();
	});

	async function connect(): Promise<void> {
		machineStatus = MachineConnectionEvent.CONNECTING;
		try {
			// getMachine() retries a failed first connection, and only resolves once
			// connected, so the initial CONNECTED event has already fired by now.
			const machine = await getMachine();
			if (!listening) {
				machine.on('connectionstatechange', (e) => (machineStatus = e.eventType));
				listening = true;
			}
			// A client that connected once but later dropped needs reconnecting itself.
			if (!machine.isConnected()) await machine.connect();
			machineStatus = machine.isConnected()
				? MachineConnectionEvent.CONNECTED
				: MachineConnectionEvent.DISCONNECTED;
		} catch {
			machineStatus = MachineConnectionEvent.DISCONNECTED;
		}
	}
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#snippet statusMessage(text: string)}
	<div class="grid min-h-dvh place-items-center" role="status">
		<FlickerText {text} size="xl" />
	</div>
{/snippet}

{#if machineStatus === MachineConnectionEvent.CONNECTING || machineStatus === MachineConnectionEvent.DIALING || machineStatus === MachineConnectionEvent.RECONNECTING}
	{@render statusMessage('Loading...')}
{:else if machineStatus === MachineConnectionEvent.CONNECTED}
	<PauseBanner />
	{@render children()}
{:else if machineStatus === MachineConnectionEvent.DISCONNECTING || machineStatus === MachineConnectionEvent.DISCONNECTED || machineStatus === MachineConnectionEvent.RECONNECTION_FAILED}
	<div class="grid min-h-dvh place-content-center justify-items-center gap-6">
		<div role="status">
			<FlickerText text="Disconnected" size="xl" />
		</div>
		<Button variant="primary" onclick={() => connect()}>Retry</Button>
	</div>
{/if}

<InfoModal connectionStatus={machineStatus} />
