import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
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
