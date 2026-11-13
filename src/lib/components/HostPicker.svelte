<script lang="ts">
	import type { SlackUser } from '#lib/receptionbot.ts';
	import LabeledInput from './LabeledInput.svelte';

	interface Props {
		label: string;
		users: SlackUser[];
		onselect: (user: SlackUser | undefined) => void;
		placeholder?: string;
		helpText?: string;
		disabled?: boolean;
		query?: string;
	}

	let {
		label,
		users,
		onselect,
		placeholder,
		helpText,
		disabled,
		query = $bindable('')
	}: Props = $props();

	const uid = $props.id();
	const listId = `${uid}-listbox`;
	const MAX_RESULTS = 8;

	let open = $state(false);
	let activeIndex = $state(-1);

	const displayName = (user: SlackUser) => user.real_name || user.display_name || user.name;

	const matches = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return [];
		const ranked: { user: SlackUser; rank: number }[] = [];
		for (const user of users) {
			const names = [user.real_name, user.display_name, user.name]
				.filter(Boolean)
				.map((n) => n.toLowerCase());
			// Prefer a name that starts with the query, then any word that does, then a substring hit.
			let rank = Infinity;
			for (const name of names) {
				if (name.startsWith(q)) rank = Math.min(rank, 0);
				else if (name.split(/[\s._-]+/).some((word: string) => word.startsWith(q)))
					rank = Math.min(rank, 1);
				else if (name.includes(q)) rank = Math.min(rank, 2);
			}
			if (rank !== Infinity) ranked.push({ user, rank });
		}
		return ranked
			.sort((a, b) => a.rank - b.rank || displayName(a.user).localeCompare(displayName(b.user)))
			.slice(0, MAX_RESULTS)
			.map(({ user }) => user);
	});

	const expanded = $derived(open && matches.length > 0);

	function choose(user: SlackUser) {
		onselect(user);
		query = displayName(user);
		open = false;
		activeIndex = -1;
	}

	function oninput() {
		onselect(undefined);
		open = true;
		activeIndex = -1;
	}

	function onkeydown(event: KeyboardEvent) {
		switch (event.key) {
			case 'ArrowDown':
				event.preventDefault();
				open = true;
				activeIndex = Math.min(activeIndex + 1, matches.length - 1);
				break;
			case 'ArrowUp':
				event.preventDefault();
				activeIndex = Math.max(activeIndex - 1, 0);
				break;
			case 'Enter':
				// Pick the highlighted (or only) match instead of submitting the form.
				if (expanded && (activeIndex >= 0 || matches.length === 1)) {
					event.preventDefault();
					choose(matches[Math.max(activeIndex, 0)]);
				}
				break;
			case 'Escape':
				open = false;
				activeIndex = -1;
				break;
		}
	}
</script>

<div class="relative">
	<LabeledInput
		{label}
		{placeholder}
		{helpText}
		{disabled}
		bind:value={query}
		role="combobox"
		autocomplete="off"
		aria-autocomplete="list"
		aria-expanded={expanded}
		aria-controls={listId}
		aria-activedescendant={expanded && activeIndex >= 0
			? `${uid}-option-${activeIndex}`
			: undefined}
		{oninput}
		{onkeydown}
		onfocus={() => (open = true)}
		onblur={() => (open = false)}
	/>
	<ul
		id={listId}
		role="listbox"
		aria-label={label}
		hidden={!expanded}
		class="absolute inset-x-0 top-full z-10 mt-1 max-h-96 overflow-y-auto border border-gray-400 bg-black font-mono"
	>
		{#each matches as user, i (user.id)}
			<!-- Keyboard selection is handled by the combobox input via aria-activedescendant. -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<li
				id="{uid}-option-{i}"
				role="option"
				aria-selected={i === activeIndex}
				class={[
					'flex cursor-pointer items-center gap-3 px-3 py-2 text-gray-400',
					i === activeIndex && 'bg-gray-800 text-white'
				]}
				onmousedown={(e) => e.preventDefault()}
				onpointerenter={() => (activeIndex = i)}
				onclick={() => choose(user)}
			>
				{#if user.image}
					<img src={user.image} alt="" class="size-8 rounded-full" />
				{/if}
				<span class="flex flex-col">
					{displayName(user)}
					{#if user.display_name && user.display_name !== displayName(user)}
						<small class="text-xs text-gray-400">@{user.display_name}</small>
					{/if}
				</span>
			</li>
		{/each}
	</ul>
</div>
