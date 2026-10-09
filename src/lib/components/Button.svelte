<script lang="ts">
	import type { HTMLButtonAttributes } from 'svelte/elements';
	import { cn } from '#lib/cn.ts';

	type Variant = 'outline' | 'ghost' | 'primary' | 'secondary';

	interface Props extends HTMLButtonAttributes {
		variant?: Variant;
	}

	const { variant = 'outline', class: className, children, ...rest }: Props = $props();

	const variants: Record<Variant, string> = {
		primary: 'text-black border-0 bg-green-500 enabled:hover:brightness-125',
		secondary: 'text-black border-0 bg-pink-500 enabled:hover:brightness-125',
		outline: 'border-gray-400 text-gray-300 enabled:hover:border-white enabled:hover:text-white',
		ghost: 'border-transparent text-gray-300 enabled:hover:border-white enabled:hover:text-white'
	};
</script>

<button
	{...rest}
	class={cn(
		'w-full cursor-pointer self-start border px-4 py-2 font-mono disabled:cursor-not-allowed disabled:opacity-40',
		variants[variant],
		className
	)}
>
	{@render children?.()}
</button>
