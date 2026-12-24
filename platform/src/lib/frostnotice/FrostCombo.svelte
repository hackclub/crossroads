<script>
	// The frost's notice on Home (FrostEvent.svelte has its data): a bar along
	// the top with the heading, and across from it the countdown on a
	// split-flap board with the leaderboard's tile on its end; then the blurb
	// and your embers; then the grants in one frozen window: one frame, one
	// sheet of ice running behind all four panes, and the ice is the
	// control: point at it to see what a press does, press it to lay embers.
	//
	// Under the frost every colour c comes out about (218, 217, 245) − c, so
	// colours are picked for how they come out (see FrostEvent.svelte).
	import SplitFlapDisplay from '../SplitFlapDisplay.svelte';
	// The rail's wood, made seamless to tile along a plank, and turned for the cross planks.
	import wood from '../assets/ice/wood-plank.webp';
	import woodAcross from '../assets/ice/wood-across.webp';

	// n: the notice's data, read live (FrostEvent.svelte). dev: the dev
	// panel, to render at the foot. planks: boarded up, with wooden planks
	// nailed around the box (dev panel's "Wooden planks"; drawn in the Figma
	// file first).
	let { n, dev, planks = false } = $props();

	// The countdown on a split-flap board like the landing page's,
	// "2D 09H 41M", the minutes flipping over as they go.
	const flaps = $derived.by(() => {
		if (n.ends === null || n.over) return '';
		const mins = Math.max(0, Math.floor((n.ends - n.now) / 60000));
		const two = (x) => String(x).padStart(2, '0');
		const d = Math.floor(mins / 1440);
		const hm = `${two(Math.floor((mins % 1440) / 60))}H ${two(mins % 60)}M`;
		return d ? `${d}D ${hm}` : hm;
	});
	// Pointing at the countdown scrambles it: the board takes random
	// letters for a moment, then flips its way back to the time.
	let scrambled = $state('');
	let settling = false;
	const FLAPS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789';
	function scramble() {
		if (settling || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		settling = true;
		scrambled = Array.from(flaps, (c) => (c === ' ' ? ' ' : FLAPS[Math.floor(Math.random() * FLAPS.length)])).join('');
		setTimeout(() => (scrambled = ''), 260);
		setTimeout(() => (settling = false), 1800);
	}

	let board = $state(false);
	const many = (k) => (k === 1 ? 'ember' : 'embers');
	const press = $derived(Math.min(n.LAY, n.balance));
	const share = (g) => Math.min(1, g.melted / g.ice);
	const pct = (g) => Math.floor(share(g) * 100);
	const by = (g) => (g.thawed_by_you ? 'you' : (g.thawed_by ?? 'someone'));
</script>

<div class="notice" class:boarded={planks} style:--wood={planks ? `url(${wood})` : null} style:--wood-across={planks ? `url(${woodAcross})` : null}>
	{#if planks}
		<!-- Posts down the sides, and planks across the top and bottom laid
		     over their ends and nailed to them. -->
		<div class="planks" aria-hidden="true">
			<span class="post left"></span>
			<span class="post right"></span>
			<span class="plank top"><i></i><i></i></span>
			<span class="plank bottom"><i></i><i></i></span>
		</div>
	{/if}
	<!-- A bar along the top: the heading, and across from it the countdown
	     with the leaderboard's tile on its end, ruled off from the rest. -->
	<div class="masthead">
		<h2 id="frost-title">The frost has come</h2>
		<div class="corner">
			{#if n.over}
				<p class="small">Counting has ended</p>
			{:else if flaps}
				<div class="clock">
					<button
						class="tile"
						aria-pressed={board}
						aria-controls="frost-body"
						aria-label={board ? 'Back to the grants' : 'Leaderboard'}
						title={board ? 'Back to the grants' : 'Leaderboard'}
						onclick={() => (board = !board)}
					>
						<span>
							{#if board}
								<svg viewBox="0 0 16 16" width="17" height="17" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" /></svg>
							{:else}
								<svg viewBox="0 0 18 16" width="22" height="20" aria-hidden="true"><rect x="0.5" y="7" width="5" height="8.5" rx="1" /><rect x="6.5" y="1.5" width="5" height="14" rx="1" /><rect x="12.5" y="4.5" width="5" height="11" rx="1" /></svg>
							{/if}
						</span>
					</button>
					<div role="timer" aria-label={n.left} onpointerenter={scramble}>
						<div aria-hidden="true"><SplitFlapDisplay text={scrambled || flaps} columns={10} size="sm" centered /></div>
					</div>
				</div>
			{/if}
		</div>
	</div>

	<div class="intro">
		<p class="blurb">
			Overnight, ice crept over the whole line. Every hour you ship before midnight on {n.deadline || 'the deadline'} earns
			{n.perHour} embers: lay them on the grant you want, and melt its ice. It’s a community event: everyone’s embers melt the same ice, and every grant that thaws, thaws for all of us!
		</p>
		<div class="side">
			<p class="purse">
				<img class="ember" src={n.emberPic} alt="" draggable="false" /><strong>{n.fmt(n.balance)}</strong>
				{many(n.balance)}
			</p>
		</div>
	</div>

	<div id="frost-body" class="body">
		{#if board}
			<div class="board">
				<h3>Most embers laid</h3>
				{#if n.leaders.length}
					<ol class="leaders">
						{#each n.leaders as l, i (i)}
							<li class:you={l.you}>
								<span class="rank">{i + 1}</span>
								<span class="who">
									{l.you ? 'You' : l.name}
									{#if n.GRANTS[l.favorite]}<span class="favorite">{n.GRANTS[l.favorite].short}</span>{/if}
								</span>
								<span class="laid"><img class="ember-sm" src={n.emberPic} alt="" draggable="false" />{n.fmt(l.laid)}</span>
							</li>
						{/each}
					</ol>
					<p class="small muted">
						{#if n.laid && !n.leaders.some((l) => l.you)}You’ve laid {n.fmt(n.laid)} {many(n.laid)}.{' '}{/if}People
						whose profiles aren’t public show as “Someone”.
					</p>
				{:else}
					<p class="muted">No one has laid any embers yet.</p>
				{/if}
			</div>
		{:else}
			{#if n.problem}<p class="problem" role="alert">{n.problem}</p>{/if}
			<ul class="window" style="--sheet: url({n.iceSheet})">
				{#each n.grants as g, i (g.id)}
					{@const info = n.GRANTS[g.id]}
					{@const done = n.thawed(g)}
					<li class:thawed={done} class:just={n.just.has(g.id)} style="--i: {i}; --i2: {i % 2}">
						{#if done}
							<div class="pane"><img class="pic" src={info.pic} alt="" draggable="false" /></div>
						{:else}
							<button
								class="pane"
								class:laying={n.laying === g.id}
								disabled={n.over || !n.balance || n.laying !== null}
								aria-label="Lay {n.fmt(press)} {many(press)} on the {info.name}"
								onclick={() => n.lay(g.id)}
							>
								<img class="pic" src={info.pic} alt="" draggable="false" />
								<span class="ice" style="height: {(1 - share(g)) * 100}%"></span>
								<span class="tag" aria-hidden="true">{n.laying === g.id ? 'Laying…' : `Lay ${n.fmt(press)} ${many(press)}`}</span>
							</button>
						{/if}
						<div class="label">
							<h3>{info.name}</h3>
							<p class="small muted">{done ? `Thawed by ${by(g)}` : `${pct(g)}% melted`}</p>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</div>

	{@render dev()}
</div>

<style>
	.notice {
		--ice-track: rgb(188 177 155); /* comes out navy */
		--ember: rgb(0 89 195); /* comes out the ember stone's orange */
		--frame: rgb(160 158 168); /* comes out a dark, cold grey */
		--glass: rgb(14 11 8); /* comes out a pale, clear blue-white */
		--gap: 8px;
		max-width: var(--content);
		margin: 20px auto 8px;
		padding: 22px 32px 24px;
		border-radius: var(--radius);
		background: var(--car-bg);
		color: var(--text);
		display: grid;
		gap: 20px;
	}

	/* Boarded up. The planks lie under the page's frost like everything
	   else, so the wood frosts over with the box. --t is a plank's width,
	   --in how far it lies over the box, --over how far the cross planks
	   run past the posts. */
	.boarded { --t: 28px; --in: 8px; --over: 14px; position: relative; border-radius: 0; margin-top: 28px; margin-bottom: 28px; }
	.planks { position: absolute; inset: 0; pointer-events: none; }
	.planks span {
		position: absolute;
		border-radius: 2px;
		box-shadow: 0 1px 3px rgb(0 0 0 / 0.55);
		--stain: linear-gradient(rgb(69 52 27 / 0.8), rgb(69 52 27 / 0.8));
	}
	.post {
		top: calc(var(--in) - var(--t));
		bottom: calc(var(--in) - var(--t));
		width: var(--t);
		background: var(--stain), var(--wood) 0 0 / 240px 320px;
	}
	.post.left { left: calc(var(--in) - var(--t)); }
	.post.right { right: calc(var(--in) - var(--t)); }
	.plank {
		left: calc(var(--in) - var(--t) - var(--over));
		right: calc(var(--in) - var(--t) - var(--over));
		height: var(--t);
		background: var(--stain), var(--wood-across) 0 0 / 320px 240px;
	}
	.plank.top { top: calc(var(--in) - var(--t)); }
	.plank.bottom { bottom: calc(var(--in) - var(--t)); }
	/* Two nails where each plank crosses a post. */
	.plank i {
		position: absolute;
		top: calc(var(--t) / 2 - 7px);
		width: 3px;
		height: 4px;
		border-radius: 1px;
		background: rgb(12 11 10);
		box-shadow: 0 10px 0 rgb(12 11 10);
	}
	.plank i:first-child { left: calc(var(--over) + var(--t) / 2 - 1.5px); }
	.plank i:last-child { right: calc(var(--over) + var(--t) / 2 - 1.5px); }

	.masthead { display: flex; justify-content: space-between; align-items: center; gap: 24px; padding-bottom: 16px; margin-bottom: -4px; border-bottom: 1px solid rgb(255 255 255 / 0.25); }
	.masthead h2 { margin: 0; }
	.corner p { margin: 0; }
	.intro { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; }
	h2 { font-size: clamp(36px, 3.4vw, 50px); }
	.blurb { margin: 0; max-width: 64ch; }
	.side { flex: none; display: grid; justify-items: end; gap: 8px; }
	.corner { flex: none; display: flex; align-items: center; gap: 18px; }
	.body { display: grid; gap: 20px; }
	/* The landing page's board, a touch larger, with bigger letters on the
	   tiles to read easily. Its colours are set again so that under the
	   frost it comes out as it does there: a black frame, dark grey tiles,
	   light letters. */
	.clock { flex: none; display: flex; --split-flap-padding: 4; }
	.clock :global(.board) { background: rgb(208 207 235); border-color: transparent; box-shadow: none; }
	.clock :global(.cell .top) { background: rgb(191 190 218); }
	.clock :global(.cell .bottom) { background: rgb(198 197 225); }
	.clock :global(.cell .falling) { background: rgb(188 187 215); }
	.clock :global(.cell .rising) { background: rgb(198 197 225); }
	.clock :global(.cell .top span) { color: rgb(0 0 10); }
	.clock :global(.cell .bottom span) { color: rgb(10 10 24); }
	.clock :global(.cell .hinge) { background: rgb(218 217 245); }
	.clock :global(.cell .bevel) { box-shadow: none; }
	.clock :global(.cell.sm) { font-size: 21px; }
	.purse { display: flex; align-items: baseline; gap: 10px; margin: 0; font-size: 24px; }
	.purse strong { font-size: 46px; line-height: 1; font-variant-numeric: tabular-nums; }
	.ember { align-self: center; width: 42px; height: auto; filter: invert(1); }

	/* The tile: one more flap on the end of the countdown's board, with a
	   podium on it, in the board's own colours. */
	.clock > div, .clock > div > div { display: flex; }
	/* The podium is in ember orange, so it stands apart from the digits and
	   reads as something to press. */
	.tile { display: flex; align-self: stretch; padding: 5px 2px 5px 5px; border: 0; border-radius: 0; background: rgb(208 207 235); color: var(--ember); cursor: pointer; }
	.tile span { display: grid; place-items: center; align-self: center; width: 38px; height: 38px; background: rgb(191 190 218); transition: background-color 0.15s, transform 0.15s; }
	.tile svg { fill: currentColor; }
	.tile:hover span { background: rgb(156 155 183); /* comes out a lighter grey */ }
	.tile:active span { transform: translateY(1px); }
	.tile:focus-visible { outline: 3px solid var(--ember); outline-offset: 3px; }

	/* One window in one frame: the grid's gaps are the frame's bars, and the
	   ice is one sheet that runs on behind all four panes. */
	.window {
		list-style: none;
		margin: 6px 0 0;
		padding: 0;
		position: relative;
		container-type: inline-size;
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		grid-template-rows: auto auto;
		column-gap: var(--gap);
	}
	.window::before {
		content: '';
		grid-column: 1 / -1;
		grid-row: 1;
		margin: calc(-1 * var(--gap));
		border-radius: 18px;
		background: var(--frame);
		box-shadow: 0 14px 28px -18px rgb(255 255 255 / 0.9);
	}
	.window li { display: grid; grid-row: 1 / span 2; grid-template-rows: subgrid; }
	/* Placed by hand, since the frame already takes the whole first row. */
	.window li:nth-child(1) { grid-column: 1; }
	.window li:nth-child(2) { grid-column: 2; }
	.window li:nth-child(3) { grid-column: 3; }
	.window li:nth-child(4) { grid-column: 4; }
	.pane {
		position: relative;
		height: 168px;
		overflow: hidden;
		display: grid;
		place-items: center;
		padding: 0;
		border: 0;
		border-radius: 6px;
		background: var(--glass);
		color: inherit;
		font: inherit;
	}
	.window li:first-child .pane { border-radius: 12px 6px 6px 12px; }
	.window li:last-child .pane { border-radius: 6px 12px 12px 6px; }
	button.pane { cursor: pointer; }
	button.pane:disabled { cursor: default; }
	.pane:focus-visible { outline: 3px solid var(--ember); outline-offset: 3px; }
	.pic { max-width: 60%; max-height: 104px; width: auto; height: auto; filter: invert(1); }
	.ice {
		position: absolute;
		inset: auto 0 0 0;
		/* Sized to the whole window and moved along by the pane's place in
		   it, so the cracks carry on from one pane to the next. Pinned at the
		   bottom, so as it melts the top just wears away. */
		background: var(--sheet) calc(var(--i) * -1 * ((100cqw - 3 * var(--gap)) / 4 + var(--gap))) 100% / 100cqw auto no-repeat;
		opacity: 0.85;
		border-top: 2px solid #000;
		transition: height 0.9s cubic-bezier(0.16, 1, 0.3, 1), border-color 0.2s;
	}
	/* What a press does, said on the ice when it's pointed at. */
	.tag {
		position: absolute;
		inset: auto 0 14px;
		justify-self: center;
		width: max-content;
		padding: 5px 14px;
		border-radius: 999px;
		background: #fff; /* comes out nearly black */
		color: #000; /* comes out frost-white */
		font-size: 19px;
		opacity: 0;
		transform: translateY(4px);
		transition: opacity 0.15s, transform 0.2s cubic-bezier(0.16, 1, 0.3, 1);
	}
	button.pane:not(:disabled):is(:hover, :focus-visible) .tag,
	.pane.laying .tag { opacity: 1; transform: none; }
	button.pane:not(:disabled):is(:hover, :focus-visible) .ice,
	.pane.laying .ice { border-top-color: var(--ember); }

	/* A thawed pane has nothing in front of it, and warm light behind. */
	.thawed .pane { background: rgb(0 40 120); }
	.just .ice { transition-duration: 1.6s; }
	.just .pic { animation: lift 1.4s cubic-bezier(0.16, 1, 0.3, 1) 0.5s both; }
	@keyframes lift { from { transform: translateY(6px) scale(0.96); } }

	.label { padding-top: 16px; text-align: center; }
	.label h3 { font-size: 23px; line-height: 1.15; text-wrap: balance; }
	.label p { margin: 2px 0 0; font-variant-numeric: tabular-nums; }


	.problem { margin: 0; color: var(--danger); }

	.board { display: grid; gap: 12px; }
	.board h3 { font-size: 26px; }
	.leaders { list-style: none; margin: 0; padding: 0; display: grid; grid-auto-flow: column; grid-template-rows: repeat(5, auto); column-gap: 48px; }
	.leaders li {
		display: grid;
		grid-template-columns: 2.5ch 1fr auto;
		align-items: center;
		gap: 16px;
		padding: 6px 4px;
		border-bottom: 1px solid rgb(255 255 255 / 0.18);
		font-size: 22px;
	}
	.rank { color: var(--muted); font-variant-numeric: tabular-nums; text-align: right; }
	.you .who { font-weight: 700; }
	.favorite { margin-left: 12px; font-size: 0.85em; font-weight: 400; color: var(--muted); }
	.laid { display: flex; align-items: center; gap: 8px; font-variant-numeric: tabular-nums; }
	.ember-sm { width: 28px; height: auto; filter: invert(1); }

	@media (max-width: 820px) {
		.notice { margin-inline: 16px; padding: 22px 20px 24px; }
		.boarded { --t: 18px; --in: 6px; --over: 2px; margin-top: 20px; margin-bottom: 20px; }
		.plank i { top: calc(var(--t) / 2 - 5px); box-shadow: 0 6px 0 rgb(12 11 10); }
		.intro { flex-direction: column; gap: 12px; }
		.masthead { flex-direction: column; align-items: flex-start; gap: 12px; }
		.corner { flex-wrap: wrap; }
		.leaders { grid-auto-flow: row; grid-template-rows: none; }
		.side { justify-items: start; }
		/* Two by two: each pane keeps its own frame, and the sheet runs on
		   across each row. */
		.window { --gap: 24px; grid-template-columns: repeat(2, 1fr); grid-template-rows: none; row-gap: 22px; padding-inline: 8px; }
		.window::before { content: none; }
		.window li, .window li:nth-child(n) { grid-row: auto; grid-column: auto; grid-template-rows: auto auto; }
		.pane, .window li:is(:first-child, :last-child) .pane { height: 150px; border-radius: 10px; box-shadow: 0 0 0 8px var(--frame); }
		.ice { background-position-x: calc(var(--i2) * -1 * ((100cqw - var(--gap)) / 2 + var(--gap))); }
	}
	@media (prefers-reduced-motion: reduce) {
		.ice, .tag { transition: none; }
		.just .pic { animation: none; }
	}
</style>
