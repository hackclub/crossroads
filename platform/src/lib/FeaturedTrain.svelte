<script>
	// The featured train on Home, from the Figma frame "Home (featured
	// projects train added)" (node 396:11681, its "display train" 397:12433):
	// red corrugated boxcars rolling along a track in front of dark
	// mountains, each car carrying two featured projects, one either side of
	// its door, with the special stamps stuck on them beside them.
	//
	// The projects come from GET /featured-projects (api/featured.go): the
	// ones reviewers most recently gave the Stamp of Excellence, topped up
	// with recently approved ones. Clicking one opens its maker's profile
	// with it picked out.
	//
	// It rolls on its own, and loops forever, and keeps rolling under the
	// pointer. It can be dragged either way, or swiped sideways on a trackpad,
	// and a throw glides on and settles back to rolling. Its wheels turn as
	// far as it moves, whichever way that is. Sizes are the
	// Figma's, in px, at any window width: a narrow window just sees less of
	// the train.
	//
	// The cars and couplers are the Figma's own layers, exported as pictures
	// (boxcar.webp, wheel.webp, coupler.webp), so their textures, blend modes and edges
	// are exactly the Figma's. The train is drawn at S of the Figma's size;
	// the projects on it, their pictures and stamps are full size.
	import { onMount } from 'svelte';
	import { get, peek } from './api.js';
	import { hours } from './format.js';
	import mountains from './assets/featured/mountains.svg';
	import gravel from './assets/featured/gravel.webp';
	import gravelMask from './assets/featured/gravel-mask.svg';
	import gravelMaskTall from './assets/featured/gravel-mask-tall.svg';
	import boxcar from './assets/featured/boxcar.webp';
	import wheelPic from './assets/featured/wheel.webp';
	import coupler from './assets/featured/coupler.webp';
	import bridgeBack from './assets/featured/bridge-back.webp';
	import bridgeFront from './assets/featured/bridge-front.webp';

	const S = 0.92; // the train's size, as a share of the Figma's
	const CAR = 870.79 * S; // a car's width (Figma "Group 25", 870.79 × 296)
	const GAP = 30.21 * S; // between cars, where the coupler shows
	const SPEED = 42; // px a second, rolling on its own
	const EASE = 0.45; // s: how quickly it comes to a stop, or gets going again

	let projects = $state(peek('/featured-projects') ?? null);
	onMount(() => {
		get('/featured-projects')
			.then((list) => (projects = list))
			.catch(() => {}); // it's a bonus on Home: without it, there's no train
	});

	// Two projects a car. An odd number of projects goes round twice, so every
	// car is full; the second time round is only to look at.
	const cars = $derived.by(() => {
		if (!projects?.length) return [];
		const seats = projects.map((p) => ({ p, again: false }));
		if (seats.length % 2) seats.push(...projects.map((p) => ({ p, again: true })));
		const out = [];
		for (let i = 0; i < seats.length; i += 2) out.push([seats[i], seats[i + 1]]);
		return out;
	});
	// One run of the train; it repeats to fill the window, plus one run before
	// the real one so it can be pulled right as well as left.
	const unit = $derived(cars.length * (CAR + GAP));
	let width = $state(1440);
	const copies = $derived(unit ? Math.ceil(width / unit) + 2 : 0);

	// The real run's left edge, in px from the window's left. It stays in
	// (-unit, 0] while the train loops, so the copies always cover the window.
	// It starts with the first car cut off at the left, as in the Figma.
	let x = $state(-525 * S);
	let v = -SPEED; // px/s; negative rolls left
	// How far it has rolled, in px, unwrapped, so the wheels never jump.
	let rolled = $state(0);
	// Wheels 49.4755px across in the Figma: a turn every π × that.
	const spin = $derived(((rolled * 360) / (Math.PI * 49.4755 * S)) % 360);
	// Moves the train dx px (positive is right), and turns its wheels.
	function roll(dx, wrapped = true) {
		x = wrapped ? wrap(x + dx) : x + dx;
		rolled += dx;
	}
	let focused = false;
	let drag = null; // { id, start, last, at, moved, v }
	let reduced = false;
	const wrap = (n) => (unit ? (((n % unit) + unit) % unit) - unit : n);

	let viewport;
	onMount(() => {
		const motion = matchMedia('(prefers-reduced-motion: reduce)');
		reduced = motion.matches;
		const onMotion = () => (reduced = motion.matches);
		motion.addEventListener('change', onMotion);

		let frame;
		let then = performance.now();
		const tick = (now) => {
			const dt = Math.min((now - then) / 1000, 0.1);
			then = now;
			if (!drag && unit) {
				const target = focused || reduced || document.hidden ? 0 : -SPEED;
				v += (target - v) * (1 - Math.exp(-dt / EASE));
				if (Math.abs(v) < 0.5 && target === 0) v = 0;
				if (v) roll(v * dt, !focused);
			}
			frame = requestAnimationFrame(tick);
		};
		frame = requestAnimationFrame(tick);
		return () => {
			cancelAnimationFrame(frame);
			motion.removeEventListener('change', onMotion);
		};
	});

	// ---- Dragging ----
	function down(e) {
		if (drag || (e.pointerType === 'mouse' && e.button !== 0)) return;
		drag = { id: e.pointerId, start: e.clientX, last: e.clientX, at: performance.now(), moved: false, v: 0 };
		v = 0;
	}
	function move(e) {
		if (drag?.id !== e.pointerId) return;
		const dx = e.clientX - drag.last;
		if (!drag.moved && Math.abs(e.clientX - drag.start) > 6) {
			drag.moved = true;
			// Only now: a tap on a card still follows its link.
			viewport.setPointerCapture(e.pointerId);
		}
		if (!drag.moved) return;
		const now = performance.now();
		const dt = Math.max(now - drag.at, 1) / 1000;
		// Smoothed, for the throw when it's let go.
		drag.v = drag.v * 0.6 + (dx / dt) * 0.4;
		drag.last = e.clientX;
		drag.at = now;
		roll(dx);
	}
	function up(e) {
		if (drag?.id !== e.pointerId) return;
		const thrown = drag.moved && performance.now() - drag.at < 80 ? drag.v : 0;
		if (drag.moved) suppressClick = true;
		drag = null;
		// It glides on for a moment, then settles back to rolling.
		v = Math.max(-2500, Math.min(2500, thrown));
	}
	// A drag ends with a click on whatever it started on: that click isn't
	// one, so it doesn't open a profile.
	let suppressClick = false;
	function click(e) {
		if (!suppressClick) return;
		suppressClick = false;
		e.preventDefault();
		e.stopPropagation();
	}

	// A sideways trackpad swipe moves the train, rather than going to the next
	// page as it does elsewhere on Home (RailTrain.svelte).
	function wheel(e) {
		if (e.ctrlKey || Math.abs(e.deltaX) <= Math.abs(e.deltaY)) return;
		e.preventDefault();
		e.stopPropagation();
		roll(-e.deltaX * (e.deltaMode === 1 ? 16 : 1));
		v = 0;
	}

	// Tabbing to a card stops the train and brings the card into view.
	function focusin(e) {
		focused = true;
		const card = e.target.closest('.seat');
		if (!card) return;
		const r = card.getBoundingClientRect();
		const box = viewport.getBoundingClientRect();
		const margin = Math.min(80, box.width / 10);
		if (r.left < box.left + margin) roll(box.left + margin - r.left, false);
		else if (r.right > box.right - margin) roll(box.right - margin - r.right, false);
	}
	function focusout(e) {
		if (viewport.contains(e.relatedTarget)) return;
		focused = false;
		x = wrap(x);
	}

	const profile = (p) => `/people/${p.owner.id}?project=${p.id}`;
	const shortName = (name) => (name.length > 12 ? name.slice(0, 11) + '…' : name);
	// Up to three stamps a side: right first, then left, as in the Figma.
	const side3 = (stamps, right) => stamps.filter((_, i) => (i % 6 < 3) === right).slice(0, 3);
	const tilt = (id) => (id % 2 ? 5.95 : -5.65);
	let failed = $state({}); // screenshots and pictures that didn't load
	// Quoted: Vite inlines the small SVG masks as data: URLs.
	const scenery = `--gravel: url("${gravel}"); --mask: url("${gravelMask}"); --mask-tall: url("${gravelMaskTall}")`;
</script>

<svelte:window bind:innerWidth={width} />

{#if cars.length}
	<section class="featured" aria-labelledby="featured-title" style="{scenery}; --s: {S}">
		<h2 id="featured-title" class="visually-hidden">Featured projects</h2>
		<!-- The scenery, behind the train. -->
		<div class="stage" aria-hidden="true">
			<img class="mountains" src={mountains} alt="" />
			<div class="gravel back"></div>
		</div>
		<div class="track-run" aria-hidden="true"></div>
		<div class="stage" aria-hidden="true">
			<div class="gravel front-1"></div>
			<div class="gravel front-2"></div>
			<div class="gravel front-3"></div>
		</div>
		<!-- The viaduct the train runs over, from "Home (ice)" (Group 84):
		     two rows of stone arches, the front one a little lower. -->
		<div class="stage" aria-hidden="true">
			<img class="bridge back-arches" src={bridgeBack} alt="" />
			<img class="bridge front-arches" src={bridgeFront} alt="" />
		</div>

		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class="viewport"
			class:dragging={drag?.moved}
			bind:this={viewport}
			onpointerdown={down}
			onpointermove={move}
			onpointerup={up}
			onpointercancel={up}
			onclickcapture={click}
			onwheel={wheel}
			onfocusin={focusin}
			onfocusout={focusout}
			ondragstart={(e) => e.preventDefault()}
		>
			<div class="strip" style="translate: {x - unit}px 0; --spin: {spin}deg">
				{#each { length: copies } as _, copy}
					{#each cars as seats, c}
							<div class="car" inert={copy !== 1} aria-hidden={copy !== 1 || undefined}>
								<!-- The four wheels, under the car and its bogie frames. -->
								{#each [31.562, 111.746, 716.542, 796.726] as left}
									<img class="wheel" src={wheelPic} alt="" draggable="false" style="left: calc({left}px * var(--s))" />
								{/each}
								<img class="boxcar" src={boxcar} alt="" draggable="false" />

							{#each seats as { p, again }, s (s)}
								{@const key = `${p.id}`}
								<div class="seat" style="left: {s ? 526.8 : 65.8}px" inert={again || undefined} aria-hidden={again || undefined}>
									<a class="open" href={profile(p)} draggable="false" aria-label="{p.name}, by {p.owner.name}{p.excellent ? ', awarded the Stamp of Excellence' : ''}. Open their profile"></a>
									<span class="name">{p.name}</span>
									<span class="shot">
										{#if p.screenshot_url && !failed['s' + key]}
											<img src={p.screenshot_url} alt="" draggable="false" loading="lazy" onerror={() => (failed['s' + key] = true)} />
										{/if}
										<span class="maker">
											{#if p.owner.slack_id && !failed['a' + key]}
												<img src="https://cachet.dunkirk.sh/users/{p.owner.slack_id}/r" alt="" draggable="false" loading="lazy" onerror={() => (failed['a' + key] = true)} />
											{:else}
												<i class="initial">{p.owner.name.slice(0, 1)}</i>
											{/if}
											{shortName(p.owner.name)}
										</span>
										<span class="links">
											{#if p.demo_url}<a class="tag demo" href={p.demo_url} target="_blank" rel="noreferrer" draggable="false">Demo</a>{/if}
											{#if p.repo_url}<a class="tag repo" href={p.repo_url} target="_blank" rel="noreferrer" draggable="false">Repo</a>{/if}
										</span>
										{#if p.approved_seconds}<span class="hours">{hours(p.approved_seconds)}</span>{/if}
									</span>
									<p class="description">{p.description}</p>
									{#each [true, false] as right}
										{#each side3(p.stamps, right) as st, i (st.id)}
											<span class="stamp" style="left: {right ? 212 : -42}px; top: {25 + i * 48}px; rotate: {tilt(st.id + i)}deg" title={st.type.name}>
												{#if st.type.image_url}<img src={st.type.image_url} alt="" draggable="false" loading="lazy" />{/if}
											</span>
										{/each}
									{/each}
								</div>
							{/each}
						</div>
						<!-- The coupler to the next car, behind both. -->
						<div class="coupler" aria-hidden="true"><img src={coupler} alt="" draggable="false" /></div>
					{/each}
				{/each}
			</div>
		</div>
	</section>
{/if}

<style>
	/* Laid out as the Figma's display train, from the top of its mountains
	   (frame y 884), in the frame's px. It's full-bleed out of .main, and
	   starts up behind the bottom of the project list, as the mountains do in
	   the Figma. */
	.featured {
		position: relative;
		height: 925px; /* to the foot of the Figma frame (y 1809), through the viaduct */
		margin-inline: calc(50% - 50vw);
		margin-top: -167px;
		margin-bottom: -96px; /* its gravel runs to the bottom of the page */
		overflow: hidden;
		pointer-events: none;
		font-family: 'Crimson Pro', Georgia, serif;
		font-size-adjust: none; /* the Figma's sizes, not app.css's Cute Font ones */
	}
	/* The 1728px frame, centred, stretching sideways on wider windows. Things
	   in it are placed by the frame's x as a share of 1728. */
	.stage { position: absolute; inset: 0 auto 0 50%; width: max(1728px, 100%); translate: -50% 0; }
	.mountains {
		position: absolute;
		left: calc(-294 / 1728 * 100%);
		top: 0;
		width: calc(2401 / 1728 * 100%);
		max-width: none;
		height: 576px;
	}
	/* Gravel banks: the dirt texture (512px tiles) under a tint, cut to the
	   Figma's ragged outline. Each is offset as its Figma fill was. */
	.gravel {
		position: absolute;
		width: calc(2259 / 1728 * 100%);
		height: 212px;
		mask: var(--mask) 0 0 / 100% 100% no-repeat;
	}
	.back {
		left: calc(-283 / 1728 * 100%);
		top: 542px;
		opacity: 0.5;
		background: linear-gradient(rgb(0 0 0 / 0.6), rgb(0 0 0 / 0.6)), var(--gravel) 135px -78.26px / 512px 512px;
	}
	.front-1 {
		left: calc(-285 / 1728 * 100%);
		top: 572px;
		background: linear-gradient(rgb(131 135 124 / 0.19), rgb(131 135 124 / 0.19)), var(--gravel) 133px -85px / 512px 512px;
	}
	/* Mirrored, and a little taller. */
	.front-2 {
		left: calc(-408 / 1728 * 100%);
		top: 576px;
		height: 236px;
		scale: -1 1;
		mask-image: var(--mask-tall);
		background: linear-gradient(rgb(0 0 0 / 0.22), rgb(0 0 0 / 0.22)), var(--gravel) -183px -78.26px / 512px 512px;
	}
	.front-3 {
		left: calc(-483 / 1728 * 100%);
		top: 592px;
		background: linear-gradient(rgb(0 0 0 / 0.6), rgb(0 0 0 / 0.6)), var(--gravel) 133px -53px / 512px 512px;
	}
	/* The viaduct, its two "Subtract" layers exported as pictures, the
	   arches cut through so the backdrop shows. Placed by the frame's x and
	   y like the rest; its height follows its width so the arches keep
	   their shape on wide windows. */
	.bridge { position: absolute; max-width: none; height: auto; }
	.back-arches { left: calc(-151 / 1728 * 100%); top: 596px; width: calc(1965.212 / 1728 * 100%); }
	.front-arches { left: calc(-71 / 1728 * 100%); top: 615.25px; width: calc(1850.783 / 1728 * 100%); }
	/* The track, seen from the side: the Figma's "Rail/Track" squeezed to 43px,
	   the same tie and rail textures as the track in app.css. */
	.track-run {
		position: absolute;
		inset: 560px 0 auto;
		height: 43px;
		background: url('./assets/rail/tie.webp') 0 0 / 90.625px 90.625px repeat-x;
	}
	/* The steel rail along its top ("Rail bottom", 10.9px). */
	.track-run::before {
		content: '';
		position: absolute;
		inset: -2.3px 0 auto;
		height: 10.9px;
		background: url('./assets/rail/rail.webp') 0 0 / 45.417px 45.417px repeat-x;
	}

	/* ---- The train ----
	   Its bottom stays on the rail (frame y 1445) at any --s. */
	.viewport {
		position: absolute;
		inset: calc(561px - 296px * var(--s)) 0 auto;
		height: calc(296px * var(--s));
		pointer-events: auto;
		touch-action: pan-y; /* up and down still scrolls the page */
		user-select: none;
		-webkit-user-select: none;
		cursor: grab;
	}
	.viewport.dragging { cursor: grabbing; }
	.viewport.dragging .seat a { pointer-events: none; }
	.strip { position: absolute; top: 0; left: 0; display: flex; will-change: translate; }
	.car { position: relative; flex: none; width: calc(870.79px * var(--s)); height: calc(296px * var(--s)); z-index: 1; }
	/* The Figma's export covers the car's strokes too, which reach a little
	   past its box: 872.374 × 297.261, from (-0.428, -1.261). */
	.boxcar {
		position: absolute;
		left: calc(-0.428px * var(--s));
		top: calc(-1.261px * var(--s));
		width: calc(872.374px * var(--s));
		height: calc(297.261px * var(--s));
		max-width: none;
		pointer-events: none;
	}
	/* Each wheel turns about its middle as the train rolls. */
	.wheel {
		position: absolute;
		top: calc(246.524px * var(--s));
		width: calc(49.4755px * var(--s));
		height: calc(49.4755px * var(--s));
		max-width: none;
		rotate: var(--spin);
		pointer-events: none;
	}
	/* "Rail/Coupler", behind both cars, reaching 15.79px into the one before. */
	.coupler { position: relative; flex: none; width: calc(30.21px * var(--s)); }
	.coupler img {
		position: absolute;
		left: calc(-15.79px * var(--s));
		top: calc(246px * var(--s));
		width: calc(60.11px * var(--s));
		height: calc(19.321px * var(--s));
		max-width: none;
	}

	/* Under the frost the train carries its own (FrostFilter.svelte), above
	   the page's (z-index 16). Piece by piece, not the whole strip: each
	   wheel's frost turns with it, and a turning wheel doesn't make a whole
	   car's filter run again every frame. */
	:global(.frosted) .strip { z-index: 17; }
	:global(.frosted) :is(.boxcar, .wheel, .seat, .coupler img) { filter: url(#ice-wide); }

	/* ---- A project on a car ---- */
	.seat { position: absolute; top: 26px; width: 208px; height: 187px; color: #fff; text-align: center; }
	/* The whole card opens the profile; the Demo and Repo chips are links of
	   their own on top. */
	.open { position: absolute; inset: -6px; z-index: 1; border-radius: 4px; }
	.open:focus-visible { outline: 3px solid #fff; outline-offset: 2px; }
	.name {
		position: absolute;
		left: 50%;
		top: 0;
		max-width: 300px;
		translate: -50% 0;
		overflow: hidden;
		font-size: 16px;
		line-height: 15.669px;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.shot {
		position: absolute;
		left: 0;
		top: 24px;
		width: 208px;
		height: 117px;
		overflow: hidden;
		border: 3px solid #d9d1c5;
		border-radius: 2px;
		background: var(--navy-deep);
	}
	.shot > img { position: absolute; inset: 0; width: 100%; height: 100%; max-width: none; object-fit: cover; }
	.seat:hover .shot, .seat:focus-within .shot { border-color: #fff; }
	/* Chips on the screenshot: black on the Figma's pale card stock. */
	.maker, .tag { color: #000; text-shadow: none; border-radius: 1px; }
	.maker {
		position: absolute;
		left: 2px;
		top: 2px;
		display: flex;
		align-items: center;
		gap: 3px;
		height: 16px;
		padding: 0 4px 0 2px;
		font-size: 14px;
		line-height: 15.669px;
		background: #d9d1c5;
	}
	.maker img, .maker .initial { width: 12px; height: 12px; flex: none; object-fit: cover; }
	.maker .initial { display: grid; place-items: center; font-size: 10px; font-style: normal; background: var(--navy); color: #fff; }
	.links { position: absolute; left: 4px; top: 95px; display: flex; gap: 2px; }
	.tag { position: relative; z-index: 2; width: 33px; height: 13px; font-size: 12px; line-height: 13px; text-decoration: none; }
	.tag.demo { background: #e4c9e1; }
	.tag.repo { background: #cbccdf; }
	.tag:hover { text-decoration: underline; }
	.tag:focus-visible { outline: 2px solid #fff; outline-offset: 1px; }
	.hours { position: absolute; right: 5px; bottom: 4px; font-size: 12px; line-height: 15.669px; }
	.description {
		position: absolute;
		left: 0;
		top: 148px;
		width: 208px;
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 4;
		line-clamp: 4;
		overflow: hidden;
		font-size: 14px;
		line-height: 15.669px;
		overflow-wrap: anywhere;
	}
	.stamp { position: absolute; width: 38px; height: 40px; display: grid; place-items: center; }
	.stamp img { max-width: 36px; max-height: 40px; filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.5)); }

	.visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
	@media (max-width: 820px) {
		.featured { margin-top: -120px; margin-bottom: -72px; }
	}
</style>
