<script>
	// The frost's notice above the train on Home: the frost has come, and its
	// grants are sealed in ice (GET /api/frost; backend api/frost.go). Every
	// hour someone ships before the deadline earns them embers, which they
	// lay on the grant they want (POST /api/frost/embers); a grant thaws once
	// its ice is all melted. This has its data; what it looks like is
	// frostnotice/FrostCombo.svelte.
	//
	// It opens from nothing, pushing the train down. On the visit the frost
	// first comes it waits for the frost to settle, then rises. While it's
	// open it asks again every minute, so the ice melts as people lay embers.
	//
	// It's always seen through frost, which turns every colour c into about
	// (218, 217, 245) − c, so its colours are picked for how they come out,
	// and its pictures are stored or drawn negative to come out as themselves.
	import { onMount, untrack } from 'svelte';
	import { api } from './api.js';
	import { frost, refreshFrost, ARRIVAL_MS } from './frost.svelte.js';
	import FrostDev from './FrostDev.svelte';
	import { isDevMode } from './api.js';
	import FrostCombo from './frostnotice/FrostCombo.svelte';
	import { notice } from './frostnotice/style.svelte.js';
	// Photos from Wikimedia Commons, all public domain or CC0, cut out:
	// MS-Arc-Mouse.jpg and Sony-MDR-CD580-Headphones.jpg (Evan-Amos), IBM
	// Model M13.png (Raymangold22), Computer monitor remix transparent.png
	// (AGreuet, after Zzubnik).
	import mousePic from './assets/ice/grants/mouse.webp';
	import keyboardPic from './assets/ice/grants/keyboard.webp';
	import headphonesPic from './assets/ice/grants/headphones.webp';
	import monitorPic from './assets/ice/grants/monitor.webp';
	// A photo of cracked lake ice, stored reversed against the frost
	// (frost − photo) so that under the frost it comes out as itself.
	import iceSheet from './assets/ice/ice-sheet.webp';
	import emberPic from './assets/ice/ember.webp';

	let { open = false } = $props();

	// The grants, by the ids the backend uses. Placeholders until they're settled.
	const GRANTS = {
		mouse: { name: 'Mouse grant', short: 'Mouse', pic: mousePic },
		keyboard: { name: 'Keyboard grant', short: 'Keyboard', pic: keyboardPic },
		audio: { name: 'Audio peripheral grant', short: 'Audio', pic: headphonesPic },
		monitor: { name: 'Monitor grant', short: 'Monitor', pic: monitorPic }
	};
	const LAY = 50; // embers each press lays

	const goal = $derived(frost.goal);
	const perHour = $derived(goal?.embers_per_hour ?? 10);
	const grants = $derived((goal?.grants ?? []).filter((g) => GRANTS[g.id]));
	const balance = $derived(Math.max(0, (goal?.embers?.earned ?? 0) - (goal?.embers?.laid ?? 0)));
	const thawed = (g) => g.melted >= g.ice;
	const done = $derived(grants.filter(thawed).length);
	const leaders = $derived(goal?.leaders ?? []);
	const laid = $derived(goal?.embers?.laid ?? 0);

	const fmt = (n) => Math.floor(n).toLocaleString('en-US');

	// The deadline, and how long is left, to the minute.
	let now = $state(Date.now());
	const ends = $derived(goal ? Date.parse(goal.ends_at) : null);
	const over = $derived(ends !== null && now >= ends);
	const left = $derived.by(() => {
		if (ends === null || over) return '';
		const mins = Math.floor((ends - now) / 60000);
		const d = Math.floor(mins / 1440);
		const h = Math.floor((mins % 1440) / 60);
		const m = mins % 60;
		if (d) return `${d} day${d === 1 ? '' : 's'}, ${h} hour${h === 1 ? '' : 's'} left`;
		if (h) return `${h} hour${h === 1 ? '' : 's'}, ${m} minute${m === 1 ? '' : 's'} left`;
		return `${m} minute${m === 1 ? '' : 's'} left`;
	});
	const deadline = $derived(
		ends === null
			? ''
			: new Date(ends - 1).toLocaleDateString('en-US', { month: 'long', day: 'numeric', timeZone: 'America/New_York' })
	);

	// Laying embers: one press at a time, and the answer is the whole frost.
	let laying = $state(null); // the grant whose press is on its way
	let problem = $state('');
	async function lay(id) {
		laying = id;
		problem = '';
		try {
			frost.goal = await api('POST', '/frost/embers', { grant: id, embers: Math.min(LAY, balance) });
		} catch (err) {
			problem = err.message;
			refreshFrost();
		} finally {
			laying = null;
		}
	}

	// A grant that thaws while it's on screen gets its moment; ones already
	// thawed when the notice first had them don't.
	let known = null; // ids thawed at the last answer
	let just = $state(new Set());
	$effect(() => {
		const nowThawed = new Set(grants.filter(thawed).map((g) => g.id));
		const fresh = known && goal ? [...nowThawed].filter((id) => !known.has(id)) : [];
		if (fresh.length) untrack(() => (just = new Set([...just, ...fresh])));
		if (goal) known = nowThawed;
	});

	// Opening: two frames first, so a fresh load paints it folded; while the
	// frost is coming in (the first visit since it came), once it has mostly
	// settled.
	let shown = $state(false);
	$effect(() => {
		if (!open) {
			shown = false;
			return;
		}
		let timer;
		const frame = requestAnimationFrame(() => {
			timer = setTimeout(() => (shown = true), frost.arriving ? ARRIVAL_MS * 0.6 : 150);
		});
		return () => {
			cancelAnimationFrame(frame);
			clearTimeout(timer);
		};
	});

	// Back on Home: ask again, so embers earned or taken back elsewhere
	// (a ship, a review) show without a reload.
	let wasOpen = open;
	$effect(() => {
		if (open && !wasOpen) refreshFrost();
		wasOpen = open;
	});

	// What the notice shows, read live.
	const n = {
		GRANTS, LAY, fmt, emberPic, iceSheet, thawed, lay,
		get grants() { return grants; },
		get balance() { return balance; },
		get done() { return done; },
		get leaders() { return leaders; },
		get laid() { return laid; },
		get perHour() { return perHour; },
		get left() { return left; },
		get over() { return over; },
		get ends() { return ends; },
		get now() { return now; },
		get deadline() { return deadline; },
		get laying() { return laying; },
		get problem() { return problem; },
		get just() { return just; }
	};
	// The planks (a dev panel switch) only show in dev mode.
	let dev = $state(false);

	onMount(() => {
		isDevMode().then((d) => (dev = d));
		const tick = setInterval(() => {
			now = Date.now();
			if (open && !over && !laying) refreshFrost();
		}, 60000);
		return () => clearInterval(tick);
	});
</script>

<section class="frost-notice" class:shown data-frost-ready aria-labelledby="frost-title" inert={!open || undefined}>
	<div class="fold">
		{#snippet devPanel()}<FrostDev />{/snippet}
		<div class="rise"><FrostCombo {n} dev={devPanel} planks={dev && notice.planks} /></div>
	</div>
</section>

<style>
	/* Folding: the section's height opens from nothing, pushing the train
	   down, and the notice rises into it. */
	.frost-notice {
		display: grid;
		grid-template-rows: 0fr;
		transition: grid-template-rows 0.45s cubic-bezier(0.65, 0, 0.35, 1);
	}
	.frost-notice.shown { grid-template-rows: 1fr; transition-duration: 0.8s; }
	/* Its colours are picked for under the frost, so it carries a frost of
	   its own (FrostFilter.svelte) and sits above the page's (z-index 16):
	   that way it's the same in either theme, and while the page's fades. */
	.frost-notice { position: relative; z-index: 17; }
	.fold { min-height: 0; overflow: hidden; filter: url(#ice-still); }

	.rise {
		opacity: 0;
		transform: translateY(40px) scale(0.97);
		transition: opacity 0.3s ease-in, transform 0.4s cubic-bezier(0.55, 0, 1, 0.45);
	}
	.shown .rise {
		opacity: 1;
		transform: none;
		transition: opacity 0.5s ease-out 0.15s, transform 0.9s cubic-bezier(0.16, 1, 0.3, 1) 0.15s;
	}

	@media (prefers-reduced-motion: reduce) {
		.frost-notice, .rise { transition: none !important; }
	}
</style>
