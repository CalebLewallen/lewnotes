<script lang="ts">
	import InstanceSettings from '#lib/components/settings/InstanceSettings.svelte';
</script>

<svelte:head><title>Instance · lewnotes</title></svelte:head>

<header class="mb-8">
	<p class="text-muted-foreground text-xs tracking-[0.18em] uppercase">settings</p>
	<h1 class="mt-1 text-3xl font-semibold tracking-tight">Instance</h1>
	<p class="text-muted-foreground mt-2 max-w-2xl text-sm">
		Name the instance and set the address people use to reach this server. The address is baked
		into device tokens, login links, and the command shown to connect a machine.
	</p>
</header>

<InstanceSettings />
