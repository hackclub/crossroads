<script>
	// Admin tab: Poirot settings and sending every project's Lapse timelapses
	// to Poirot for processing (POST /api/admin/poirot/lapses,
	// backend/api/poirot.go).
	import { onMount } from 'svelte';
	import { api, get } from '../api.js';

	let busy = $state(false);
	let msg = $state(null);
	let settings = $state(null);
	let poirotEnabled = $state(true);
	let settingsLoading = $state(true);
	let savingSettings = $state(false);

	onMount(async () => {
		try {
			settings = await get('/admin/review-settings');
			poirotEnabled = settings.poirot_enabled;
		} catch (e) {
			msg = { tone: 'warn', text: e.message };
		} finally {
			settingsLoading = false;
		}
	});

	async function setPoirotEnabled(e) {
		const on = e.currentTarget.checked;
		savingSettings = true;
		msg = null;
		try {
			settings = await api('PATCH', '/admin/review-settings', { poirot_enabled: on });
			poirotEnabled = settings.poirot_enabled;
			msg = { tone: 'good', text: on ? 'Poirot is on in review.' : 'Poirot is off in review.' };
		} catch (err) {
			e.currentTarget.checked = poirotEnabled;
			msg = { tone: 'warn', text: err.message };
		} finally {
			savingSettings = false;
		}
	}

	async function sendAll() {
		if (!confirm('Send every project\'s Lapse timelapses to Poirot? This asks Lapse about all public and linked timelapses and sends their playback URLs to Poirot.')) return;
		busy = true;
		msg = null;
		try {
			const res = await api('POST', '/admin/poirot/lapses');
			const lapses = `${res.lapses.toLocaleString()} lapse${res.lapses === 1 ? '' : 's'}`;
			msg = res.failed
				? { tone: 'warn', text: `Sent ${lapses} to Poirot. ${res.failed} Lapse lookup${res.failed === 1 ? '' : 's'} failed.` }
				: { tone: 'good', text: `Sent ${lapses} to Poirot.` };
		} catch (e) {
			msg = { tone: 'warn', text: e.message };
		} finally {
			busy = false;
		}
	}
</script>

<section class="card stack">
	<h3>Poirot in review</h3>
	<p class="small muted">
		Controls the Poirot category bar and suggested cuts on the Lapse tab of reviews. Turning it off hides them from every reviewer
		and stops review pages from asking Poirot for data; the admin tools here still work.
	</p>
	<label class="switch-row">
		<input type="checkbox" role="switch" checked={poirotEnabled} disabled={settingsLoading || savingSettings} onchange={setPoirotEnabled} />
		<span class="switch-track" aria-hidden="true"></span>
		<span>{poirotEnabled ? 'Poirot is on in review' : 'Poirot is off in review'}</span>
	</label>

	<hr />

	<h3>Process lapses</h3>
	<p class="small muted">
		Sends every project's Lapse timelapses to Poirot for processing: public timelapses on each project's Hackatime projects, and every timelapse linked to a project.
	</p>
	<div class="row">
		<button class="btn primary" disabled={busy} onclick={sendAll}>
			{busy ? 'Sending…' : 'Send all lapses to Poirot'}
		</button>
	</div>
	{#if msg}<p class="callout {msg.tone} small" role="status">{msg.text}</p>{/if}
</section>

<style>
	.switch-row { display: inline-flex; align-items: center; gap: 12px; cursor: pointer; width: fit-content; }
	.switch-row input { position: absolute; opacity: 0; width: 1px; height: 1px; }
	.switch-track { position: relative; flex: none; width: 54px; height: 28px; border-radius: 999px; background: var(--deep); border: 1px solid var(--head); transition: background 0.15s ease, border-color 0.15s ease; }
	.switch-track::after { content: ''; position: absolute; top: 3px; left: 3px; width: 20px; height: 20px; border-radius: 50%; background: var(--text); transition: transform 0.15s ease, background 0.15s ease; }
	.switch-row input:checked + .switch-track { background: var(--good-bg); border-color: var(--good); }
	.switch-row input:checked + .switch-track::after { transform: translateX(26px); background: var(--good); }
	.switch-row input:focus-visible + .switch-track { outline: 2px solid var(--new); outline-offset: 2px; }
	.switch-row input:disabled + .switch-track { opacity: 0.55; }
</style>
