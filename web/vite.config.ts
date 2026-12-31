import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig, type Plugin } from 'vite';

const googleApiKeyPattern = /AIza[0-9A-Za-z_-]{35}/g;

// Excalidraw ships its public Firebase web config in the npm bundle. lewnotes
// never uses Excalidraw's hosted collaboration, and the literal in committed
// build output trips secret scanning, so strip it from the built chunks.
function stripBundledGoogleApiKeys(): Plugin {
	return {
		name: 'strip-bundled-google-api-keys',
		apply: 'build',
		generateBundle(_options, bundle) {
			for (const output of Object.values(bundle)) {
				if (output.type === 'chunk') {
					output.code = output.code.replace(googleApiKeyPattern, '');
				}
			}
		}
	};
}

export default defineConfig({
	plugins: [
		tailwindcss(),
		stripBundledGoogleApiKeys(),
		sveltekit({
			alias: {
				'$lib': 'src/lib'
			},
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},

			// lewnotes-core serves the built SPA; there is no Node runtime in production.
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: {
		// Dev server is reached by hostname from the lab network, not just localhost.
		allowedHosts: ['omarchy-dev.homelab.lewallen.io'],
		proxy: {
			'/api': 'http://127.0.0.1:8080'
		}
	}
});
