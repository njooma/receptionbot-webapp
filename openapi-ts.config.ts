// openapi-ts.config.ts
import { defineConfig } from '@hey-api/openapi-ts';

export default defineConfig({
	input: './luma/openapi.json',
	output: {
		path: 'src/lib/luma',
		// tsconfig.json extends `$app/tsconfig`, which hey-api's parser can't resolve.
		// It's only used to pick import extensions, so skip it.
		tsConfigPath: null,
		postProcess: ['prettier']
	},
	plugins: ['@hey-api/typescript'] // types only, no client/SDK
});
