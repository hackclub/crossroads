<script>
	// A ship as a postcard: the message side on the left (Ship #n, then
	// whatever's written there), and on the back a stamp (real postage, picked
	// by the ship's id), a postmark with its status, hours and date, and the
	// lines given. A sticky note, if any, hangs off the bottom-left corner.
	// The project's page writes the reviewer's notes on it; profiles only what
	// other people may see (api/people.go).
	import { onMount } from 'svelte';
	import { loadPostage, stampFor } from './postage.svelte.js';

	let {
		id, // the ship's, for its stamp
		number,
		status, // pending, final_check, approved, rejected or in_review: the postmark's ink
		label, // the status as written on it
		hours = null, // on the postmark
		when, // ISO date, on the postmark
		children = undefined, // the message
		lines, // <div><dt>…</dt><dd>…</dd></div> rows
		sticky = undefined,
		stuck = true // whether the sticky note is there
	} = $props();

	const shortDate = (iso) => new Date(iso).toLocaleDateString('en', { month: 'short', day: 'numeric' }).toUpperCase();
	onMount(loadPostage);
</script>

<article class="postcard {status}" class:has-notes={sticky && stuck} aria-label="Ship #{number}: {label}">
	<div class="message">
		<h3>Ship #{number}</h3>
		{@render children?.()}
	</div>
	<div class="back">
		<div class="franking" aria-hidden="true">
			<img class="stamp" src={stampFor(id)} alt="" />
			<div class="postmark">
				<span>{label}</span>
				{#if hours}<b>{hours}</b>{/if}
				<span>{shortDate(when)}</span>
			</div>
		</div>
		<dl class="lines">{@render lines()}</dl>
	</div>
	{#if sticky && stuck}<div class="sticky">{@render sticky()}</div>{/if}
</article>

<style>
	.postcard {
		--paper: #efe9dc;
		--ink: #2b2522;
		--ink-soft: #5c524c;
		--mark: #2f4566; /* postmark ink: navy while in review */
		display: grid;
		grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
		gap: 24px 28px;
		width: min(780px, 100%);
		min-height: 300px;
		padding: 28px 32px;
		color: var(--ink);
		text-shadow: none;
		/* Cream card stock with a faint warmth from the light leak. */
		background: linear-gradient(rgb(239 233 220 / 0.94), rgb(239 233 220 / 0.94)), var(--leak);
		border-radius: 6px;
		box-shadow: 0 2px 4px rgb(0 0 0 / 0.3), 0 18px 40px rgb(0 0 0 / 0.5);
	}
	.postcard.approved { --mark: #3d6b2c; }
	.postcard.rejected { --mark: #9a3b26; }
	/* The message side, written across ruled lines like the project postcard. */
	.message {
		display: flex;
		flex-direction: column;
		gap: 12px;
		flex: 1;
		min-height: 80px;
		overflow-y: auto;
		font-size: 24px;
		line-height: 40px;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		background: repeating-linear-gradient(transparent 0 39px, rgb(43 37 34 / 0.32) 39px 40px);
		background-attachment: local;
	}
	.message h3 { font-size: 36px; }
	.postcard :global(.note) { font-size: 30px; font-style: italic; line-height: 1.35; }
	.postcard :global(.sign) { margin-top: auto; font-size: 21px; color: var(--ink-soft); }
	.back {
		position: relative;
		display: flex;
		flex-direction: column;
		padding-left: 28px;
		border-left: 1px solid rgb(43 37 34 / 0.3);
	}
	/* Real postage (lib/assets/stamps), with its own perforated edge. */
	/* The stamp with the postmark hanging off its left edge, whatever its shape. */
	.franking { position: relative; align-self: flex-end; margin-left: 70px; }
	.stamp {
		display: block;
		width: auto;
		max-width: 190px;
		height: 132px;
		object-fit: contain;
		rotate: 2deg;
		filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.3));
	}
	.postmark {
		position: absolute;
		top: 30px;
		left: -82px; /* catches only the stamp's edge */
		display: grid;
		place-content: center;
		gap: 0;
		width: 116px;
		height: 116px;
		font-size: 17px;
		line-height: 1.1;
		letter-spacing: 0.06em;
		text-align: center;
		text-transform: uppercase;
		color: var(--mark);
		border: 3px solid var(--mark);
		border-radius: 50%;
		rotate: -14deg;
		opacity: 0.85;
	}
	.postmark b { font-weight: 400; font-size: 28px; letter-spacing: 0; text-transform: none; }
	.lines { display: flex; flex-direction: column; margin: 18px 0 0; }
	.lines :global(div) { display: flex; gap: 12px; padding: 6px 0 2px; font-size: 21px; border-bottom: 1px solid rgb(43 37 34 / 0.25); }
	.lines :global(dt) { flex: none; width: 96px; color: var(--ink-soft); }
	.lines :global(dd) { margin: 0; min-width: 0; overflow-wrap: anywhere; }
	/* Their notes for the reviewer: a sticky note under the message, hanging
	   off the card's corner, with the back running down beside it. */
	.postcard.has-notes .back { grid-row: span 2; }
	.sticky {
		position: relative;
		z-index: 1;
		grid-column: 1;
		grid-row: 2;
		align-self: end;
		justify-self: start;
		width: min(300px, 100%);
		margin: 0 0 -46px -50px;
		padding: 12px 16px 16px;
		color: #3b3320;
		background: linear-gradient(rgb(0 0 0 / 0.07), transparent 20px), #f2db6c;
		box-shadow: 0 1px 2px rgb(0 0 0 / 0.25), 0 10px 20px rgb(0 0 0 / 0.35);
		rotate: -3deg;
	}
	.sticky :global(.sticky-for) { font-size: 17px; letter-spacing: 0.06em; text-transform: uppercase; opacity: 0.7; }
	.sticky :global(p) { margin: 4px 0 0; font-size: 21px; line-height: 1.3; white-space: pre-line; overflow-wrap: anywhere; }
	.sticky :global(p + .sticky-for) { display: block; margin-top: 10px; }
	@media (max-width: 640px) {
		.message { overflow: visible; }
		.postcard { grid-template-columns: 1fr; padding: 22px 20px; }
		.back { padding: 20px 0 0; border-left: 0; border-top: 1px solid rgb(43 37 34 / 0.3); }
		.postcard.has-notes .back { grid-row: auto; }
		.sticky { grid-row: auto; margin: 0 0 -34px -26px; }
		.postmark { top: 20px; }
	}

	/* Under the frost: a paper darker than the frost anywhere, so it
	   comes out an even slate blue instead of flipping to brown where the frost
	   is darker (the frost takes each colour from its own), and light enough
	   that the frost's crystals stay quiet behind the words. */
	:global(.frosted) .postcard { --ink-soft: #423a35; background: linear-gradient(rgb(160 160 152 / 0.94), rgb(160 160 152 / 0.94)), var(--leak); }
</style>
