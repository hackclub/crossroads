<script>
	// Asks people with a ship waiting in the review queue to connect Lapse
	// (backend/api/lapseconnect.go), so reviewers can watch their timelapses,
	// unlisted ones too: right after their first ship, and on a later visit
	// while a hardware project waits for review (never on their first visit,
	// or a visit with another prompt). "Not now" waits three days; "I don't use Lapse" stops it in this
	// browser. It also says how connecting went when Lapse sends them back
	// (?lapse=connected&linked=2).
	import { onMount } from 'svelte';
	import { get } from './api.js';
	import { session } from './session.svelte.js';

	const SNOOZE_DAYS = 3;
	const RESULTS = {
		connected: null, // said with the count below
		denied: "Lapse wasn't connected: you said no on Lapse. You can connect it any time in Settings.",
		expired: 'That took too long, so Lapse wasn\'t connected. Try again from Settings.',
		failed: "Lapse didn't answer properly, so it wasn't connected. Try again in a minute, from Settings.",
		off: "Connecting Lapse isn't set up on this site yet."
	};

	let dialog;
	let status = $state(null);
	let result = $state(null); // { tone, text } once they're back from Lapse
	let asked = false;

	const key = () => `crossroads.lapsePrompt.${session.me?.id}`;
	function snoozed() {
		try {
			const v = localStorage.getItem(key());
			return v === 'never' || (v && Date.now() < Number(v));
		} catch {
			return false;
		}
	}
	function snooze(forever) {
		try {
			localStorage.setItem(key(), forever ? 'never' : String(Date.now() + SNOOZE_DAYS * 864e5));
		} catch {}
		dialog.close();
	}

	onMount(() => {
		window.addEventListener('crossroads:shipped', shipped);
		const params = new URLSearchParams(location.search);
		const r = params.get('lapse');
		if (r && r in RESULTS) {
			const linked = Number(params.get('linked') ?? 0);
			result =
				r === 'connected'
					? { tone: 'good', text: linked ? `Lapse connected. ${linked} timelapse${linked === 1 ? '' : 's'} linked to your projects for reviewers to watch.` : 'Lapse connected. Timelapses you publish onto your projects\' Hackatime projects get linked for reviewers, each time you ship.' }
					: { tone: 'warn', text: RESULTS[r] };
			params.delete('lapse');
			params.delete('linked');
			history.replaceState(history.state, '', location.pathname + (params.size ? `?${params}` : '') + location.hash);
		}
		return () => window.removeEventListener('crossroads:shipped', shipped);
	});

	// Not on someone's first visit (in this browser), so a newcomer isn't met
	// with prompts: it remembers when it first saw them, and asks on a later one.
	function seenBefore() {
		try {
			const k = `crossroads.lapsePrompt.firstSeen.${session.me.id}`;
			if (localStorage.getItem(k)) return true;
			localStorage.setItem(k, String(Date.now()));
		} catch {}
		return false;
	}

	// Another popup up (a stamp box, a poll, ...) means not now: it waits
	// for a later visit rather than stacking on top.
	const othersOpen = () => [...document.querySelectorAll('dialog[open]')].some((d) => d !== dialog);
	const settle = () => new Promise((r) => setTimeout(r, 2000));

	$effect(() => {
		const me = session.me;
		if (!me || asked) return;
		asked = true;
		if (result) {
			dialog.showModal();
			return;
		}
		// Never on the same visit as the public profiles or trains prompt:
		// one prompt a visit is plenty. It waits for a later one.
		const otherPrompt = !me.profile_public || me.on_landing_page === null;
		if (!seenBefore() || otherPrompt || snoozed()) return;
		// Give the other popups a moment to open first.
		Promise.all([get('/lapse'), settle()])
			.then(([s]) => {
				status = s;
				if (s.available && s.hardware_in_review && !s.connected && !dialog.open && !othersOpen()) dialog.showModal();
			})
			.catch(() => {});
	});

	// Right after they ship (the project page says so): if it was their first
	// ship, ask now, while it matters. Only "I don't use Lapse" stops this one.
	async function shipped() {
		try {
			if (localStorage.getItem(key()) === 'never') return;
		} catch {}
		try {
			const s = await get('/lapse');
			status = s;
			if (s.available && s.ships === 1 && !s.connected && !dialog.open && !othersOpen()) dialog.showModal();
		} catch {}
	}

	const connectHref = () => `/api/lapse/connect?return=${encodeURIComponent(location.pathname + location.search)}`;
</script>

<dialog class="prompt" bind:this={dialog} aria-labelledby="lapse-title">
	<div class="stack">
		{#if result}
			<h2 id="lapse-title">Lapse</h2>
			<p class="callout {result.tone}">{result.text}</p>
			<div class="row actions"><span class="spacer"></span><button type="button" class="btn primary" onclick={() => dialog.close()}>OK</button></div>
		{:else}
			<h2 id="lapse-title">{status?.expired ? 'Connect Lapse again?' : 'Recorded it on Lapse?'}</h2>
			{#if status?.expired}
				<p>Your Lapse connection ran out (they last 30 days). Your project is waiting for review: connect again so reviewers see the timelapses you've published since.</p>
			{:else}
				<p>
					{status?.ships === 1 ? 'Shipped! While it waits for review:' : 'Your project is waiting for review.'} If you recorded your work on Lapse, connect it
					so reviewers can watch your timelapses, unlisted ones too. Crossroads only reads them: it can't post, change or delete anything.
				</p>
			{/if}
			<p class="small muted">Timelapses on your projects' Hackatime projects are linked to them. You can disconnect any time in <a href="/settings" onclick={() => dialog.close()}>Settings</a>.</p>
			<div class="row actions">
				<button type="button" class="link-btn small muted" onclick={() => snooze(true)}>I don't use Lapse</button>
				<span class="spacer"></span>
				<button type="button" class="btn ghost" onclick={() => snooze(false)}>Not now</button>
				<a class="btn primary" href={connectHref()} data-sveltekit-reload>{status?.expired ? 'Connect again' : 'Connect Lapse'}</a>
			</div>
		{/if}
	</div>
</dialog>

<style>
	.prompt {
		width: min(560px, calc(100vw - 32px));
		padding: 24px 28px;
		color: var(--text);
		background: var(--row-bg);
		border: 0;
		border-radius: var(--radius);
		box-shadow: 0 24px 60px rgb(0 0 0 / 0.6);
		font-family: 'Crimson Pro', Georgia, serif;
	}
	.prompt::backdrop { background: rgb(0 0 0 / 0.7); }
	.prompt h2 { font-size: 36px; }
	.prompt p { margin: 0; }
	.prompt .btn.ghost { box-shadow: inset 0 0 0 2px var(--head); }
	.actions { align-items: center; flex-wrap: wrap; }
	.spacer { flex: 1; }
</style>
