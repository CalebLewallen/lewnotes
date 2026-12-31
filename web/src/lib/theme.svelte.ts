// Appearance preference shared by every page. The choice is stored per user on
// the server (`GET/PATCH /api/v1/prefs`) and cached in localStorage so signed-
// out pages and the first paint use the last selected theme.

export type ThemePreference =
	| 'system'
	| 'light'
	| 'dark'
	| 'solarized-light'
	| 'solarized-dark'
	| 'paper';
export type ResolvedTheme = 'light' | 'dark';
export type PaletteTheme = Exclude<ThemePreference, 'system'>;

export const THEME_PREFERENCES: ThemePreference[] = [
	'system',
	'light',
	'dark',
	'solarized-light',
	'solarized-dark',
	'paper'
];

const STORAGE_KEY = 'lewnotes.theme';
const DARK_QUERY = '(prefers-color-scheme: dark)';

function isThemePreference(value: unknown): value is ThemePreference {
	return typeof value === 'string' && (THEME_PREFERENCES as string[]).includes(value);
}

// Third-party surfaces (Excalidraw, Sonner) only understand light/dark;
// the named color schemes sit on top of that base.
function baseTheme(theme: PaletteTheme): ResolvedTheme {
	return theme === 'dark' || theme === 'solarized-dark' ? 'dark' : 'light';
}

function storedPreference(): ThemePreference {
	if (typeof localStorage === 'undefined') return 'system';
	try {
		const value = localStorage.getItem(STORAGE_KEY);
		return isThemePreference(value) ? value : 'system';
	} catch {
		return 'system';
	}
}

function systemTheme(): ResolvedTheme {
	if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return 'dark';
	return window.matchMedia(DARK_QUERY).matches ? 'dark' : 'light';
}

export const appearance = $state<{ preference: ThemePreference; resolved: ResolvedTheme }>({
	preference: storedPreference(),
	resolved: 'dark'
});

const listeners = new Set<(theme: ResolvedTheme) => void>();

function apply(): void {
	const chosen = appearance.preference === 'system' ? systemTheme() : appearance.preference;
	const resolved = baseTheme(chosen);
	const changed = appearance.resolved !== resolved;
	appearance.resolved = resolved;
	if (typeof document !== 'undefined') {
		const root = document.documentElement;
		root.classList.toggle('dark', resolved === 'dark');
		root.classList.toggle('light', resolved === 'light');
		if (chosen === 'light' || chosen === 'dark') {
			root.removeAttribute('data-theme');
		} else {
			root.dataset.theme = chosen;
		}
		root.style.colorScheme = resolved;
	}
	if (changed) {
		for (const listener of listeners) listener(resolved);
	}
}

/** Applies a preference immediately and caches it for signed-out screens. */
export function setThemePreference(
	preference: ThemePreference,
	options: { persist?: boolean } = {}
): void {
	if (!isThemePreference(preference)) return;
	appearance.preference = preference;
	if (options.persist !== false) {
		try {
			localStorage.setItem(STORAGE_KEY, preference);
		} catch {
			// Storage can be blocked; the server value still applies.
		}
	}
	apply();
}

/** Applies the value returned by the server; the server is the source of truth. */
export function applyServerTheme(preference: unknown): void {
	if (!isThemePreference(preference)) return;
	setThemePreference(preference);
}

/** Subscribe to resolved light/dark changes (used by Excalidraw). */
export function subscribeResolvedTheme(listener: (theme: ResolvedTheme) => void): () => void {
	listeners.add(listener);
	return () => listeners.delete(listener);
}

export function resolvedTheme(): ResolvedTheme {
	const chosen = appearance.preference === 'system' ? systemTheme() : appearance.preference;
	return baseTheme(chosen);
}

if (typeof window !== 'undefined') {
	apply();
	if (typeof window.matchMedia === 'function') {
		window.matchMedia(DARK_QUERY).addEventListener('change', () => {
			if (appearance.preference === 'system') apply();
		});
	}
	window.addEventListener('storage', (event) => {
		if (event.key !== STORAGE_KEY || !isThemePreference(event.newValue)) return;
		setThemePreference(event.newValue, { persist: false });
	});
}
