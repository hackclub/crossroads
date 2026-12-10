<script>
	// Admin tab: reported profiles (backend/api/profilebox.go). Each shows the
	// reports, the box as it was reported and as it is now, and either clears
	// the box or dismisses the reports; both resolve every open report of it.
	import { onMount } from 'svelte';
	import { api, get } from '../api.js';
	import ProfileBox from '../ProfileBox.svelte';
	import paper from '../assets/profile/paper.webp';

	let reports = $state([]);
	let msg = $state(null);
	let busy = $state(null); // the user_id being resolved

	// One entry per profile, its reports oldest first.
	const profiles = $derived.by(() => {
		const by = new Map();
		for (const r of reports) {
			if (!by.has(r.user_id)) by.set(r.user_id, { user_id: r.user_id, name: r.name, current_html: r.current_html, reports: [] });
			by.get(r.user_id).reports.push(r);
		}
		return [...by.values()];
	});
	const when = (iso) => new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });

	async function load() {
		try {
			reports = await get('/admin/profile-reports');
		} catch (e) {
			msg = { tone: 'warn', text: e.message };
		}
	}
	onMount(load);

	async function resolve(profile, clear) {
		busy = profile.user_id;
		msg = null;
		try {
			await api('POST', '/admin/profile-reports/resolve', { user_id: profile.user_id, clear });
			msg = { tone: 'good', text: clear ? `Cleared ${profile.name}'s box.` : `Dismissed the reports of ${profile.name}'s profile.` };
			await load();
		} catch (e) {
			msg = { tone: 'warn', text: e.message };
		} finally {
			busy = null;
		}
	}
</script>

<div class="stack">
	{#if msg}<p class="callout {msg.tone} small">{msg.text}</p>{/if}
	{#each profiles as profile (profile.user_id)}
		<section class="card stack-sm">
			<h3><a href="/people/{profile.user_id}">{profile.name}</a> · {profile.reports.length} report{profile.reports.length === 1 ? '' : 's'}</h3>
			<ul class="reasons">
				{#each profile.reports as r (r.id)}
					<li><span class="muted small">{r.reporter_name}, {when(r.created_at)}:</span> {r.reason}</li>
				{/each}
			</ul>
			<div class="row boxes">
				<div class="stack-sm">
					<span class="small muted">As reported</span>
					<div class="box" style="background-image: url({paper})"><ProfileBox html={profile.reports[0].reported_html} title="{profile.name}'s box as reported" /></div>
				</div>
				<div class="stack-sm">
					<span class="small muted">Now</span>
					<div class="box" style="background-image: url({paper})"><ProfileBox html={profile.current_html} title="{profile.name}'s box now" /></div>
				</div>
			</div>
			<details>
				<summary class="small">Its HTML now</summary>
				<pre>{profile.current_html || '(empty)'}</pre>
			</details>
			<div class="row">
				<button class="btn primary small" disabled={busy !== null} onclick={() => resolve(profile, true)}>Clear the box</button>
				<button class="btn ghost small" disabled={busy !== null} onclick={() => resolve(profile, false)}>Dismiss</button>
			</div>
		</section>
	{:else}
		<p class="muted">No profiles reported.</p>
	{/each}
</div>

<style>
	.reasons { margin: 0; padding-left: 20px; }
	.boxes { flex-wrap: wrap; gap: 20px; }
	.box { width: 345px; height: 149px; background-size: 100% 100%; border-radius: 4px; }
	pre { max-height: 240px; overflow: auto; font-size: 13px; white-space: pre-wrap; overflow-wrap: anywhere; }
	.btn.ghost { box-shadow: inset 0 0 0 2px var(--head); }
</style>
