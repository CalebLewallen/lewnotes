import { error } from '@sveltejs/kit';

import { api, ApiError } from '#lib/api';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	if (!params.path) error(404, 'Whiteboard not found');
	try {
		return { board: await api.getWhiteboard(fetch, params.path) };
	} catch (e) {
		if (e instanceof ApiError && e.status === 404) error(404, 'Whiteboard not found');
		throw e;
	}
};
