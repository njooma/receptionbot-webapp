<script lang="ts">
	type Size = 'sm' | 'md' | 'lg' | 'xl';

	interface Props {
		text: string;

		/// Controls both base size and overlay size in an attempt to make them overlap.
		/// Override with `baseSize` or `overlaySize`.
		size?: Size;

		/// Size just the base text
		baseSize?: string;

		/// Size the overlay text
		overlaySize?: string;
	}

	const { text, size = 'md', baseSize, overlaySize }: Props = $props();

	const sizes: Record<Size, { base: string; overlay: string }> = {
		sm: { base: 'text-2xl', overlay: 'text-sm' },
		md: { base: 'text-4xl', overlay: 'text-xl' },
		lg: { base: 'text-6xl', overlay: 'text-4xl' },
		xl: { base: 'text-8xl', overlay: 'text-6xl' }
	};

	const bSize = $derived(baseSize !== undefined ? baseSize : sizes[size].base);
	const oSize = $derived(overlaySize !== undefined ? overlaySize : sizes[size].overlay);
</script>

<div class="inline-grid items-baseline *:col-start-1 *:row-start-1">
	<!-- Dims in step with the overlay's flicker. With reduced motion the sign stays lit, so stay dim. -->
	<span
		class={[
			'font-mono font-black text-green-500 motion-safe:animate-flicker-dim motion-reduce:opacity-35',
			bSize
		]}
	>
		{text}
	</span>
	<span
		class={[
			'font-marker text-pink-300 uppercase [text-shadow:0_0_0.1em_var(--color-pink-200),0_0_0.3em_var(--color-pink-500),0_0_0.6em_var(--color-pink-600),0_0_1.2em_var(--color-pink-700),0_0_2.4em_var(--color-pink-700)] motion-safe:animate-flicker',
			oSize
		]}
	>
		{text}
	</span>
</div>
