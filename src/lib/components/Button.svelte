<script lang="ts">
	import type { HTMLButtonAttributes } from 'svelte/elements';

	type Variant = 'outline' | 'ghost' | 'primary';

	interface Props extends Omit<HTMLButtonAttributes, 'class'> {
		variant?: Variant;
	}

	const { variant = 'outline', children, ...rest }: Props = $props();

	const variants: Record<Variant, string> = {
		primary: 'bg-green-500 enabled:hover:brightness-125',
		outline: 'border-gray-400 text-gray-300 enabled:hover:border-white enabled:hover:text-white',
		ghost: 'border-transparent text-gray-300 enabled:hover:border-white enabled:hover:text-white'
	};
</script>

<button
	{...rest}
	class={[
		'cursor-pointer self-start border px-4 py-2 font-mono disabled:cursor-not-allowed disabled:opacity-40',
		variants[variant]
	]}
>
	{@render children?.()}
</button>
