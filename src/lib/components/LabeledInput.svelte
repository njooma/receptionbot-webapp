<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';

	interface Props extends Omit<HTMLInputAttributes, 'id' | 'class'> {
		label: string;
		helpText?: string;
		value?: string;
		/** Rendered inside the underline, before the input (e.g. an icon). */
		start?: Snippet;
	}

	let { label, type = 'text', helpText, value = $bindable(''), start, ...rest }: Props = $props();
	const uid = $props.id();
</script>

<label
	for="{uid}-input"
	class="flex flex-col gap-2 font-mono text-gray-400 focus-within:text-white"
>
	{label}
	<span class="flex items-center gap-2 border-b border-gray-400 focus-within:border-white">
		{@render start?.()}
		<input {...rest} id="{uid}-input" {type} bind:value class="min-w-0 flex-1 focus:outline-none" />
	</span>
	{#if helpText}
		<small class="text-sm text-gray-400">{helpText}</small>
	{/if}
</label>
