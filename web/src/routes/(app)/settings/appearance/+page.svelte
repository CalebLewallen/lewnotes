<script lang="ts">
	import AppearanceSettings from '#lib/components/settings/AppearanceSettings.svelte';
</script>

<svelte:head><title>Appearance · lewnotes</title></svelte:head>

<header class="mb-8">
	<p class="text-muted-foreground text-xs tracking-[0.18em] uppercase">settings</p>
	<h1 class="mt-1 text-3xl font-semibold tracking-tight">Appearance</h1>
	<p class="text-muted-foreground mt-2 max-w-2xl text-sm">
		Choose a theme for the web app, including Solarized and Paper palettes, or follow your
		device's system setting.
	</p>
</header>

<AppearanceSettings />
