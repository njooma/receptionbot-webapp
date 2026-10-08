<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';

	interface Props extends Omit<HTMLInputAttributes, 'id' | 'class'> {
		label: string;
		helpText?: string;
		value?: string;
	}

	let { label, type = 'text', helpText, value = $bindable(''), ...rest }: Props = $props();
	const uid = $props.id();
</script>

<label
	for="{uid}-input"
	class="flex flex-col gap-2 font-mono text-gray-400 focus-within:text-white"
>
	{label}
	<input
		{...rest}
		id="{uid}-input"
		{type}
		bind:value
		class="border-b border-gray-400 focus:border-white focus:outline-none"
	/>
	{#if helpText}
		<small class="text-sm text-gray-400">{helpText}</small>
	{/if}
</label>
