<script lang="ts">
	import '../app.css';
	import '#lib/theme.svelte.js';

	let { children } = $props();
</script>

{@render children()}
