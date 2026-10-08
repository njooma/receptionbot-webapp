<script lang="ts">
	import type { HTMLInputTypeAttribute } from 'svelte/elements';

	interface Props {
		label: string;
		type?: HTMLInputTypeAttribute;
		placeholder?: string;
		helpText?: string;
	}

	const { label, type = 'text', placeholder, helpText }: Props = $props();
	const uid = $props.id();
</script>

<label
	for="{uid}-input"
	class="flex flex-col gap-2 font-mono text-gray-400 focus-within:text-white"
>
	{label}
	<input
		id="{uid}-input"
		{type}
		{placeholder}
		class="border-b border-gray-400 focus:border-white focus:outline-none"
	/>
	{#if helpText}
		<small class="text-sm text-gray-400">{helpText}</small>
	{/if}
</label>
