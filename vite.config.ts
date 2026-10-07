import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},

			// adapter-auto only supports some environments, see https://svelte.dev/docs/kit/adapter-auto for a list.
			// If your environment is not supported, or you settled on a specific environment, switch out the adapter.
			// See https://svelte.dev/docs/kit/adapters for more information about adapters.
			adapter: adapter({ pages: 'dist' }),
			router: { type: 'hash' },
			output: { bundleStrategy: 'inline' }
		})
	],
	build: {
		// With the inline bundle, CSS lives in index.html but emitted files land in _app/immutable/assets,
		// so relative font URLs would 404. Inline the woff2 fonts (every current browser uses them).
		assetsInlineLimit: (file) => (file.endsWith('.woff2') ? true : undefined)
	}
});
