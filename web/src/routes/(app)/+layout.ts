import { redirect } from '@sveltejs/kit';

import { api, ApiError, setCSRF } from '#lib/api';
import { applyServerTheme } from '#lib/theme.svelte.js';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ fetch }) => {
	try {
		const me = await api.me(fetch);
		setCSRF(me.csrf_token);
		const [{ tree }, prefs] = await Promise.all([
			api.tree(fetch),
			api.getPrefs(fetch).catch(() => null)
		]);
		if (prefs) applyServerTheme(prefs.theme);
		return { me, tree };
	} catch (error) {
		if (error instanceof ApiError && error.status === 401) redirect(307, '/login');
		throw error;
	}
};
