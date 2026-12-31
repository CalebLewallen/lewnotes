<script lang="ts">
	import KeyRoundIcon from '@lucide/svelte/icons/key-round';
	import PaletteIcon from '@lucide/svelte/icons/palette';
	import ServerIcon from '@lucide/svelte/icons/server';
	import { untrack } from 'svelte';

	import { Button } from '$lib/components/ui/button/index.js';
	import * as Dialog from '$lib/components/ui/dialog/index.js';
	import AppearanceSettings from './AppearanceSettings.svelte';
	import DeviceTokens from './DeviceTokens.svelte';
	import InstanceSettings from './InstanceSettings.svelte';

	type Tab = 'appearance' | 'instance' | 'tokens';

	interface Props {
		open?: boolean;
		initialTab?: Tab;
	}

	let { open = $bindable(false), initialTab = 'appearance' }: Props = $props();

	let tab = $state<Tab>(untrack(() => initialTab));
	// Panels mount on first visit, then stay mounted so drafts survive tab switches.
	let visited = $state<Tab[]>(untrack(() => [initialTab]));
	let wasOpen = false;

	$effect(() => {
		if (open && !wasOpen) {
			tab = initialTab;
			visited = [initialTab];
		}
		wasOpen = open;
	});

	function select(next: Tab) {
		tab = next;
		if (!visited.includes(next)) visited = [...visited, next];
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-[85vh] overflow-hidden p-0 sm:max-w-3xl">
		<Dialog.Title class="sr-only">Settings</Dialog.Title>
		<Dialog.Description class="sr-only">
			Appearance, instance, and device token settings for this lewnotes server.
		</Dialog.Description>

		<div class="flex max-h-[85vh] min-h-[26rem]">
			<nav
				class="bg-muted/40 flex w-36 shrink-0 flex-col gap-1 border-r p-2 sm:w-40"
				aria-label="Settings sections"
			>
				<Button
					variant="ghost"
					size="sm"
					class="h-auto justify-start gap-2 px-2.5 py-2 text-sm {tab === 'appearance'
						? 'bg-background text-foreground shadow-xs'
						: 'text-muted-foreground hover:text-foreground'}"
					aria-current={tab === 'appearance' ? 'page' : undefined}
					onclick={() => select('appearance')}
				>
					<PaletteIcon class="size-4 shrink-0" />
					<span class="truncate">Appearance</span>
				</Button>
				<Button
					variant="ghost"
					size="sm"
					class="h-auto justify-start gap-2 px-2.5 py-2 text-sm {tab === 'instance'
						? 'bg-background text-foreground shadow-xs'
						: 'text-muted-foreground hover:text-foreground'}"
					aria-current={tab === 'instance' ? 'page' : undefined}
					onclick={() => select('instance')}
				>
					<ServerIcon class="size-4 shrink-0" />
					<span class="truncate">Instance</span>
				</Button>
				<Button
					variant="ghost"
					size="sm"
					class="h-auto justify-start gap-2 px-2.5 py-2 text-sm {tab === 'tokens'
						? 'bg-background text-foreground shadow-xs'
						: 'text-muted-foreground hover:text-foreground'}"
					aria-current={tab === 'tokens' ? 'page' : undefined}
					onclick={() => select('tokens')}
				>
					<KeyRoundIcon class="size-4 shrink-0" />
					<span class="truncate">Tokens</span>
				</Button>
			</nav>

			<div class="flex min-w-0 flex-1 flex-col">
				<header class="border-b px-5 py-4 pr-14 sm:px-6">
					<h2 class="text-base font-semibold tracking-tight">
						{tab === 'appearance'
							? 'Appearance'
							: tab === 'instance'
								? 'Instance'
								: 'Device tokens'}
					</h2>
					<p class="text-muted-foreground mt-0.5 text-xs">
						{tab === 'appearance'
							? 'Choose a theme for this account.'
							: tab === 'instance'
								? 'The instance name and address people use to reach this server.'
								: 'Long-lived credentials for the CLI and agents.'}
					</p>
				</header>

				<div class="min-h-0 flex-1 overflow-y-auto p-5 sm:p-6">
					{#if visited.includes('appearance')}
						<div class:hidden={tab !== 'appearance'}>
							<AppearanceSettings />
						</div>
					{/if}
					{#if visited.includes('instance')}
						<div class:hidden={tab !== 'instance'}>
							<InstanceSettings onOpenTokens={() => select('tokens')} />
						</div>
					{/if}
					{#if visited.includes('tokens')}
						<div class:hidden={tab !== 'tokens'}>
							<DeviceTokens />
						</div>
					{/if}
				</div>
			</div>
		</div>
	</Dialog.Content>
</Dialog.Root>
