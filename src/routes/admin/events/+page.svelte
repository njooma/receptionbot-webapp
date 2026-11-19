<script lang="ts">
	import FlickerText from '#lib/components/FlickerText.svelte';
	import { listEvents, type ReceptionEvent } from '#lib/receptionbot.ts';
	import { resolve } from '$app/paths';

	let _events = $state<ReceptionEvent[]>([]);
	let eventsError = $state<string>();

	const isTodayOrLater = (event: ReceptionEvent) => {
		const now = new Date();
		const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate());
		return new Date(event.starts_at) >= startOfToday;
	};

	let currentUpcomingEvents = $derived(_events.filter(isTodayOrLater));
	let pastEvents = $derived(_events.filter((event) => !isTodayOrLater(event)));

	$effect(() => {
		listEvents()
			.then((result: ReceptionEvent[]) => (_events = result))
			.catch((err: Error) => (eventsError = `Couldn't load events: ${err.message}`));
	});
</script>

<main class="mx-auto mt-4 max-w-3xl">
	<div class="my-4 flex items-center justify-between gap-4">
		<FlickerText size="lg" text="ADMIN" />
		<a
			href={resolve('/admin/events/create')}
			class="shrink-0 border-0 bg-green-500 px-4 py-2 font-mono text-black hover:brightness-125"
		>
			+ New event
		</a>
	</div>
	{#if eventsError}
		<p class="text-red-400" role="alert">{eventsError}</p>
	{:else}
		<section>
			<h1 class="font-mono text-4xl text-green-500">Current + Upcoming Events</h1>
			<ul class="mt-6 flex flex-row flex-wrap gap-4">
				{#each currentUpcomingEvents as event (event.id)}
					<li>
						{#if event.icon}
							<a href={resolve('/admin/events/[id]', { id: String(event.id) })} class="block">
								<img
									src="data:image/jpeg;base64,{event.icon}"
									alt={event.name}
									class="aspect-square w-45.25 object-cover"
								/>
							</a>
						{:else}
							<a
								href={resolve('/admin/events/[id]', { id: String(event.id) })}
								class="flex aspect-square w-45.25 flex-col justify-center border-4 border-double border-(--event-color) p-2"
								style:--event-color={event.primary_color ?? 'var(--color-green-500)'}
							>
								<p class="text-2xl text-(--event-color)">{event.name}</p>
								<time datetime={event.starts_at} class="text-gray-400">
									{new Date(event.starts_at).toLocaleTimeString([], {
										hour: 'numeric',
										minute: '2-digit'
									})}
								</time>
							</a>
						{/if}
					</li>
				{/each}
			</ul>
		</section>
		<section class="mt-8 mb-4 border-t border-gray-800 pt-4">
			<h1 class="font-mono text-3xl text-gray-400">Past Events</h1>
			<ul class="mt-6 flex flex-row flex-wrap gap-4">
				{#each pastEvents as event (event.id)}
					<li>
						{#if event.icon}
							<a href={resolve('/admin/events/[id]', { id: String(event.id) })} class="block">
								<img
									src="data:image/jpeg;base64,{event.icon}"
									alt={event.name}
									class="aspect-square w-45.25 object-cover"
								/>
							</a>
						{:else}
							<a
								href={resolve('/admin/events/[id]', { id: String(event.id) })}
								class="flex aspect-square w-45.25 flex-col justify-center border-4 border-double border-(--event-color) p-2"
								style:--event-color={event.primary_color ?? 'var(--color-green-500)'}
							>
								<p class="text-2xl text-(--event-color)">{event.name}</p>
								<time datetime={event.starts_at} class="text-gray-400">
									{new Date(event.starts_at).toLocaleTimeString([], {
										hour: 'numeric',
										minute: '2-digit'
									})}
								</time>
							</a>
						{/if}
					</li>
				{/each}
			</ul>
		</section>
	{/if}
</main>
