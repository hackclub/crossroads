<script>
	// Award a project the Stamp of Excellence from its review page (POST
	// /review/projects/{id}/excellence, backend/api/featured.go). The stamp
	// goes straight onto the project, and the project rides the featured train
	// on everyone's Home. The reviewer who gave it, or an admin, can take it
	// back.
	import { api } from '../api.js';
	import { session, isAdmin } from '../session.svelte.js';
	import { date } from '../format.js';

	let { project, excellence = $bindable(null) } = $props(); // excellence: { stamp_id, awarded_by, awarded_at } or null

	let busy = $state(false);
	let error = $state('');
	// Only the name comes back with an award, so "you" is the name matching.
	const canTakeBack = $derived(!!excellence && (isAdmin() || excellence.awarded_by === session.me?.name));

	async function award() {
		if (!confirm(`Award ${project.name} the Stamp of Excellence? It's stuck on the project straight away, and the project is featured on everyone's Home.`)) return;
		busy = true;
		error = '';
		try {
			excellence = await api('POST', `/review/projects/${project.id}/excellence`);
		} catch (e) {
			error = e.message;
		} finally {
			busy = false;
		}
	}

	async function takeBack() {
		if (!confirm(`Take the Stamp of Excellence back from ${project.name}? It comes off the project and off the featured train.`)) return;
		busy = true;
		error = '';
		try {
			await api('DELETE', `/review/projects/${project.id}/excellence`);
			excellence = null;
		} catch (e) {
			error = e.message;
		} finally {
			busy = false;
		}
	}
</script>

<span class="excellence small">
	{#if excellence}
		<span class="badge good tiny" title="Awarded {date(excellence.awarded_at)}">★ Stamp of Excellence{excellence.awarded_by ? ` from ${excellence.awarded_by}` : ''}</span>
		{#if canTakeBack}<button class="link-btn" disabled={busy} data-track="excellence.take-back" onclick={takeBack}>Take it back</button>{/if}
	{:else}
		<button class="link-btn" disabled={busy} data-track="excellence.award" onclick={award} title="For a project that stands out: the stamp goes on it and it's featured on Home">★ Award the Stamp of Excellence</button>
	{/if}
	{#if error}<span class="error" role="alert">{error}</span>{/if}
</span>

<style>
	.excellence { display: inline-flex; flex-wrap: wrap; align-items: baseline; gap: 4px 10px; }
	.error { color: var(--warn); }
</style>
