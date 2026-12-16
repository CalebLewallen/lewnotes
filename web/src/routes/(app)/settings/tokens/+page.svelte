<script lang="ts">
	import DeviceTokens from '#lib/components/settings/DeviceTokens.svelte';
</script>

<svelte:head><title>Device tokens · lewnotes</title></svelte:head>

<header class="mb-8">
	<p class="text-muted-foreground text-xs tracking-[0.18em] uppercase">settings</p>
	<h1 class="mt-1 text-3xl font-semibold tracking-tight">Device tokens</h1>
	<p class="text-muted-foreground mt-2 max-w-2xl text-sm">
		Long-lived credentials for the CLI, TUI, and agents. The usual flow is
		<code class="font-mono text-xs">lewnotes login</code>, which creates one of these after you
		approve the device. Revoke a token here if it leaks or a device is retired.
	</p>
</header>

<DeviceTokens />
