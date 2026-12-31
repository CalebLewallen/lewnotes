<script lang="ts">
	import CheckIcon from '@lucide/svelte/icons/check';
	import FileTextIcon from '@lucide/svelte/icons/file-text';
	import MonitorIcon from '@lucide/svelte/icons/monitor';
	import MoonIcon from '@lucide/svelte/icons/moon';
	import MoonStarIcon from '@lucide/svelte/icons/moon-star';
	import SunIcon from '@lucide/svelte/icons/sun';
	import SunMediumIcon from '@lucide/svelte/icons/sun-medium';

	import { api, ApiError } from '#lib/api';
	import { appearance, setThemePreference, type ThemePreference } from '#lib/theme.svelte.js';
	import * as Alert from '$lib/components/ui/alert/index.js';

	const options: {
		value: ThemePreference;
		label: string;
		description: string;
		icon: typeof SunIcon;
	}[] = [
		{
			value: 'system',
			label: 'System',
			description: 'Match your device appearance.',
			icon: MonitorIcon
		},
		{ value: 'light', label: 'Light', description: 'Light background and dark text.', icon: SunIcon },
		{
			value: 'dark',
			label: 'Dark',
			description: 'Dark background and light text.',
			icon: MoonIcon
		},
		{
			value: 'solarized-light',
			label: 'Solarized Light',
			description: 'Warm cream with cool blue accents.',
			icon: SunMediumIcon
		},
		{
			value: 'solarized-dark',
			label: 'Solarized Dark',
			description: 'Deep teal with muted solarized colors.',
			icon: MoonStarIcon
		},
		{
			value: 'paper',
			label: 'Paper',
			description: 'Cream paper with sepia ink.',
			icon: FileTextIcon
		}
	];

	let saving = $state(false);
	let error = $state('');
	let sequence = 0;

	async function choose(theme: ThemePreference) {
		if (appearance.preference === theme && !error) return;
		setThemePreference(theme);
		const current = ++sequence;
		saving = true;
		error = '';
		try {
			const saved = await api.updatePrefs(fetch, theme);
			if (current === sequence) setThemePreference(saved.theme);
		} catch (err) {
			if (current === sequence) {
				error = err instanceof ApiError ? err.message : 'Could not save your appearance setting.';
			}
		} finally {
			if (current === sequence) saving = false;
		}
	}
</script>

<div class="space-y-4">
	<div class="grid gap-3 sm:grid-cols-2" role="radiogroup" aria-label="Theme">
		{#each options as option (option.value)}
			{@const Icon = option.icon}
			{@const selected = appearance.preference === option.value}
			<button
				type="button"
				role="radio"
				aria-checked={selected}
				class="focus-visible:ring-ring/50 relative flex flex-col items-start gap-1.5 rounded-lg border p-4 text-left transition-colors outline-none focus-visible:ring-3 {selected
					? 'border-primary bg-muted/50'
					: 'border-border hover:bg-muted/40'}"
				onclick={() => void choose(option.value)}
			>
				<span class="flex w-full items-center justify-between gap-2">
					<Icon class="size-5" />
					{#if selected}
						<CheckIcon class="text-primary size-4" />
					{/if}
				</span>
				<span class="text-sm font-medium">{option.label}</span>
				<span class="text-muted-foreground text-xs">{option.description}</span>
			</button>
		{/each}
	</div>

	<p class="text-muted-foreground text-xs">
		Your choice is saved to your account and applies on every browser you sign in from. System
		follows the operating system setting and updates when it changes.
	</p>

	{#if saving}
		<p class="text-muted-foreground text-xs" role="status">Saving…</p>
	{/if}

	{#if error}
		<Alert.Root variant="destructive">
			<Alert.Title>Could not save appearance</Alert.Title>
			<Alert.Description>{error}</Alert.Description>
		</Alert.Root>
	{/if}
</div>
