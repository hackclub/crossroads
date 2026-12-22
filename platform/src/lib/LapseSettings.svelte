<script>
	// Settings' Lapse card: connect, sync now, disconnect
	// (backend/api/lapseconnect.go). Hidden where connecting isn't set up.
	import { onMount } from 'svelte';
	import { api, get } from './api.js';
	import { date } from './format.js';

	let status = $state(null);
	let busy = $state(false);
	let msg = $state(null);

	async function load() {
		try {
			status = await get('/lapse');
		} catch {
			status = null;
		}
	}
	onMount(load);

	async function run(what) {
		busy = true;
		msg = null;
		try {
			if (what === 'sync') {
				const { linked } = await api('POST', '/lapse/sync');
				msg = { tone: 'good', text: linked ? `Linked ${linked} more timelapse${linked === 1 ? '' : 's'}.` : 'Nothing new to link.' };
			} else {
				await api('DELETE', '/lapse/connection');
				msg = { tone: 'info', text: 'Disconnected. Timelapses already linked stay linked.' };
			}
			await load();
		} catch (e) {
			msg = { tone: 'warn', text: e.message };
			await load();
		} finally {
			busy = false;
		}
	}
</script>

{#if status?.available}
	<div class="card stack-sm">
		<span class="setting">Lapse</span>
		{#if status.connected}
			<p class="small">Connected as <strong>@{status.handle}</strong>{#if status.synced_at}, last checked {date(status.synced_at)}{/if}.</p>
		{:else if status.expired}
			<p class="small callout warn">Your Lapse connection ran out. Connect again to link timelapses you publish from now on.</p>
		{/if}
		<p class="small muted">
			Crossroads reads the timelapses you publish on Lapse, unlisted ones too, and links the ones on your projects' Hackatime projects to them, so
			reviewers can watch them. It checks again each time you ship. It can't post, change or delete anything on Lapse.
		</p>
		{#if msg}<p class="small callout {msg.tone}" role="status">{msg.text}</p>{/if}
		<div class="row">
			{#if status.connected}
				<button class="btn small" disabled={busy} onclick={() => run('sync')}>{busy ? 'Working…' : 'Check for new timelapses'}</button>
				<button class="btn small ghost" disabled={busy} onclick={() => run('disconnect')}>Disconnect</button>
			{:else}
				<a class="btn small primary" href="/api/lapse/connect?return=/settings" data-sveltekit-reload>{status.expired ? 'Connect again' : 'Connect Lapse'}</a>
			{/if}
		</div>
	</div>
{/if}

<style>
	.setting { font-size: 28px; }
	p { margin: 0; }
</style>
