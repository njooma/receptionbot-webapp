<script lang="ts">
	type Size = 'sm' | 'md' | 'lg' | 'xl';

	interface Props {
		text: string;
		size?: Size;
	}

	const { text, size = 'md' }: Props = $props();

	const sizes: Record<Size, { base: string; overlay: string }> = {
		sm: { base: 'text-2xl', overlay: 'text-sm' },
		md: { base: 'text-4xl', overlay: 'text-xl' },
		lg: { base: 'text-6xl', overlay: 'text-4xl' },
		xl: { base: 'text-8xl', overlay: 'text-6xl' }
	};
</script>

<div class="grid items-baseline *:col-start-1 *:row-start-1">
	<h1 class={['font-mono font-black text-green-500', sizes[size].base]}>{text}</h1>
	<h1
		class={[
			'font-marker text-pink-300 uppercase [text-shadow:0_0_0.1em_var(--color-pink-200),0_0_0.3em_var(--color-pink-500),0_0_0.6em_var(--color-pink-600),0_0_1.2em_var(--color-pink-700),0_0_2.4em_var(--color-pink-700)] motion-safe:animate-flicker',
			sizes[size].overlay
		]}
	>
		{text}
	</h1>
</div>
