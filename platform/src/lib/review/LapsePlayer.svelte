<script>
	// One Lapse timelapse, played here rather than on Lapse (whose pages
	// can't be framed), like Fabricate's player: speeds, and the position in
	// real time, since a minute of video can be an hour of work. Lapse's
	// videos are plain MP4 files.
	//
	// Fullscreen takes the whole player, not just the video, so a bar on top
	// can move between the ship's recordings without leaving it. The
	// browser's own video-only fullscreen is left alone from the page (it
	// can't be swapped for this one: that needs a second click), and stepped
	// back out of when it's opened over this one.
	//
	// On a reviewer's ship, stretches can be cut while watching: marked from
	// one moment to another in real time, and taken off the hours (the
	// review page does that). Earlier ships' recordings can't be cut: their
	// time isn't in this ship.
	import { hours, clock, cutSeconds, AUTO_DEDUCTION_PREFIX } from '#lib/format.js';
	import { track } from '#lib/usage.js';

	// tracked: count plays in staff usage (lib/usage.js). Only reviewer pages
	// set it: participants are never tracked.
	// list: every recording that can be switched to in fullscreen, in order.
	// onpick(id): leaving fullscreen on a different one than timelapse.
	// cuts: every cut on the ship, { id, lapse_id, name, from, to, reason }
	// in real seconds; null when this person can't cut. oncuts(next) is
	// handed the whole list after a change.
	// poirot: Poirot analyses by video URL / Lapse page URL, for the category
	// strip under the cut bar.
	let { timelapse, tracked = false, list = [], onpick, cuts = null, oncuts, poirot = {}, poirotLoaded = true, poirotEnabled = true } = $props();
	const SPEEDS = [0.5, 1, 1.5, 2, 4];
	// Poirot's screen-category colors
  const LABEL_COLORS = {
		idle: 'red', no_picture: 'red', off_task: 'red', video_gaming: 'red', social_media: 'red',
		watching_video: 'amber', communicating: 'amber', shopping_other: 'amber', schoolwork: 'amber',
		asking_ai: 'violet', docs_web: 'sky', setup_admin: 'sky', shopping_parts: 'sky'
	};
	const labelColor = (category) => LABEL_COLORS[category] ?? 'emerald';
	const words = (category) => String(category ?? '').replaceAll('_', ' ');

	let box = $state();
	let video = $state();
	let speed = $state(1);
	let current = $state(0);
	let duration = $state(0);
	let failed = $state(false);
	let fullscreen = $state(false);
	// The one switched to in fullscreen; until then, timelapse.
	let picked = $state(null);
	let resume = false; // play the next one when it loads: the last was playing

	const shown = $derived(list.find((t) => t.id === picked) ?? timelapse);
	const at = $derived(list.findIndex((t) => t.id === shown.id));
	const poirotItem = $derived(poirot?.[shown.playback_url] ?? poirot?.[shown.url] ?? null);
	const poirotTimeline = $derived(poirotEnabled && poirotItem?.status === 'done' ? poirotItem.timeline : null);
	const allCategories = $derived.by(() => {
		const segments = Array.isArray(poirotTimeline?.segments) ? poirotTimeline.segments : [];
		const valid = segments.filter((s) => s && typeof s.category === 'string' && Number.isFinite(s.start) && Number.isFinite(s.end) && s.end > s.start);
		if (!valid.length) return [];
		const length = Number(poirotTimeline.durationSeconds) > 0 ? Number(poirotTimeline.durationSeconds) : Math.max(...valid.map((s) => s.end), 1);
		return valid.map((s) => {
			const start = Math.max(0, Math.min(length, s.start));
			const end = Math.max(start, Math.min(length, s.end));
			return { ...s, key: `${s.category}:${start}:${end}`, startFrac: start / length, endFrac: end / length, left: (start / length) * 100, width: Math.max(((end - start) / length) * 100, 0.5) };
		});
	});
	const categories = $derived(allCategories);
	const categoryRealSeconds = (videoSeconds) => {
		const length = Number(poirotTimeline?.durationSeconds) > 0 ? Number(poirotTimeline.durationSeconds) : 1;
		return (videoSeconds / length) * shown.seconds;
	};
	const stamp = (seconds) => {
		const s = Math.max(0, Math.round(seconds));
		const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
		return h ? `${h}:${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}` : `${m}:${String(r).padStart(2, '0')}`;
	};

	// Real time per second of video: how long it tracked over how long the
	// video is.
	const scale = $derived(duration > 0 ? shown.seconds / duration : 0);
	const realAt = $derived(Math.round(current * scale));

	function setSpeed(s) {
		speed = s;
		if (video) video.playbackRate = s;
	}

	// Cutting. mark is where the cut being made starts, in real seconds.
	let mark = $state(null);
	const cutting = $derived(cuts !== null && !shown.earlier && shown.seconds > 0);
	// This recording's stretches cut on the bar, and its overall deflation:
	// an estimate in hours, for when marking each stretch is more than it's
	// worth. Together they can't come to more than it tracked.
	const mine = $derived((cuts ?? []).filter((c) => c.lapse_id === shown.id && !c.estimate).sort((x, y) => x.from - y.from));
	const estimate = $derived((cuts ?? []).find((c) => c.lapse_id === shown.id && c.estimate) ?? null);
	const listed = $derived(estimate ? [...mine, estimate] : mine);
	const marked = $derived(mine.reduce((n, c) => n + cutSeconds(c), 0));
	const toH = (s) => Math.round(s / 36) / 100;
	function setEstimate(h) {
		const others = cuts.filter((c) => c !== estimate);
		const seconds = Math.min(Math.round((Number(h) || 0) * 3600), Math.max(0, shown.seconds - marked));
		if (seconds <= 0) return oncuts?.(others);
		oncuts?.([...others, { id: estimate?.id ?? crypto.randomUUID(), lapse_id: shown.id, name: shown.name || 'Untitled', estimate: true, seconds, reason: estimate?.reason ?? '' }]);
	}
	const pct = (s) => `${(Math.min(Math.max(s, 0), shown.seconds) * 100) / shown.seconds}%`;
	// Adds from–to, taking in any cut on the same recording it overlaps so
	// no time is cut twice. replacing: the cut whose edge was dragged to
	// make it, which keeps its place and reason (and goes, dragged to
	// nothing).
	function cut(from, to, replacing = null, addedReason = '') {
		const rest = cuts.filter((c) => c !== replacing);
		if (to - from < 1) {
			if (replacing) oncuts?.(rest);
			return;
		}
		const overlapping = mine.filter((c) => c !== replacing && c.from <= to && c.to >= from);
		const merged = {
			id: replacing?.id ?? crypto.randomUUID(),
			lapse_id: shown.id,
			name: shown.name || 'Untitled',
			from: Math.min(from, ...overlapping.map((c) => c.from)),
			to: Math.max(to, ...overlapping.map((c) => c.to)),
			...(replacing?.percent != null ? { percent: replacing.percent } : {}),
			reason: [addedReason, replacing?.reason, ...overlapping.map((c) => c.reason)].filter(Boolean).join('; ')
		};
		// Cutting all of it leaves nothing for an overall deflation to take.
		const whole = merged.from <= 0 && merged.to >= shown.seconds;
		oncuts?.([...rest.filter((c) => !overlapping.includes(c) && !(whole && c === estimate)), merged]);
		mark = null;
	}
	function endCut() {
		const at = Math.min(realAt, shown.seconds);
		cut(Math.min(mark, at), Math.max(mark, at));
	}
	const uncut = (c) => oncuts?.(cuts.filter((x) => x.id !== c.id));
	const reword = (c, reason) => oncuts?.(cuts.map((x) => (x.id === c.id ? { ...x, reason } : x)));
	// The bar: dragging across it cuts that stretch; clicking a cut takes it
	// back out; clicking anywhere else jumps there in the video.
	// drag: { from, to } in real seconds, x where it started, and the cut it
	// started on, if any.
	let drag = $state(null);
	let hovered = $state(null);
	let hoverCat = $state(null);
	let scrubDrag = $state(false);
	let lastCatClick = null;
	const dragged = $derived(drag && Math.abs(drag.to - drag.from) >= 1 && drag.moved);
	const activityEdges = $derived(categories.length ? [0, 1, ...categories.flatMap((c) => [c.startFrac, c.endFrac])] : []);
	const tipLeft = (c) => Math.min(92, Math.max(8, c.left + c.width / 2));
	function along(e, bar) {
		const box = bar.getBoundingClientRect();
		return Math.min(1, Math.max(0, (e.clientX - box.left) / box.width));
	}
	// Drag on the content bar to scrub, snapping to the edges of Poirot's
	// activity when the pointer is close enough.
	function snapFraction(fraction, width, avoid = null) {
		if (!categories.length) return fraction;
		const tolerance = Math.max(0.003, 6 / Math.max(width, 1));
		let best = fraction, closest = tolerance;
		for (const edge of activityEdges) {
			if (avoid !== null && Math.abs(edge - avoid) < 1e-9) continue;
			const distance = Math.abs(edge - fraction);
			if (distance < closest) {
				best = edge;
				closest = distance;
			}
		}
		return best;
	}
	function scrubContent(e) {
		const el = e.currentTarget;
		const fraction = snapFraction(along(e, el), el.getBoundingClientRect().width);
		if (video && duration) video.currentTime = fraction * duration;
	}
	function contentDown(e) {
		if (e.button !== 0) return;
		const catEl = e.target.closest?.('.cat');
		const catKey = catEl?.dataset.catKey ?? null;
		const now = performance.now();
		if (catKey && lastCatClick?.key === catKey && lastCatClick.lapse === shown.id && now - lastCatClick.at < 400) {
			const restore = lastCatClick.time;
			lastCatClick = null;
			if (video && Number.isFinite(restore)) video.currentTime = restore;
			markCategory(catKey);
			return;
		}
		lastCatClick = catKey ? { key: catKey, lapse: shown.id, at: now, time: video?.currentTime ?? null } : null;
		e.preventDefault();
		e.currentTarget.setPointerCapture(e.pointerId);
		scrubDrag = true;
		scrubContent(e);
	}
	function contentMove(e) {
		if (scrubDrag) scrubContent(e);
	}
	function contentUp(e) {
		scrubDrag = false;
		if (e.currentTarget.hasPointerCapture?.(e.pointerId)) e.currentTarget.releasePointerCapture(e.pointerId);
	}
	function markCategory(key) {
		const c = categories.find((x) => x.key === key);
		if (!c) return;
		const from = Math.max(0, Math.min(shown.seconds, categoryRealSeconds(c.start)));
		const to = Math.max(0, Math.min(shown.seconds, categoryRealSeconds(c.end)));
		cut(from, to, null, `${AUTO_DEDUCTION_PREFIX} Poirot: ${words(c.category)}`);
		hoverCat = null;
		if (tracked) track('action', 'lapse.cut.category');
	}
	function barDown(e) {
		if (e.button !== 0) return;
		e.preventDefault();
		e.currentTarget.setPointerCapture(e.pointerId);
		const width = e.currentTarget.getBoundingClientRect().width;
		const at = snapFraction(along(e, e.currentTarget), width) * shown.seconds;
		const on = e.target.closest?.('[data-cut]')?.dataset.cut ?? null;
		const edge = e.target.closest?.('[data-edge]')?.dataset.edge ?? null;
		const c = edge && mine.find((x) => x.id === on);
		// On an edge, like trimming a clip: the other edge stays put, and
		// from–to is where the cut will be.
		if (c) drag = { from: edge === 'from' ? c.to : c.from, to: edge === 'from' ? c.from : c.to, x: e.clientX, moved: false, on, resizing: c, playing: false };
		else drag = { from: at, to: at, x: e.clientX, moved: false, on, resizing: null, playing: false };
	}
	// While dragging, the video follows the end being dragged, paused, so
	// the reviewer sees where the cut ends; it plays on after if it was.
	function barMove(e) {
		if (!drag) return;
		const raw = along(e, e.currentTarget);
		const f = snapFraction(raw, e.currentTarget.getBoundingClientRect().width, drag.from / shown.seconds);
		if (!drag.moved && Math.abs(e.clientX - drag.x) <= 4) return;
		drag.to = f * shown.seconds;
		if (!drag.moved) {
			drag.moved = true;
			drag.playing = !!video && !video.paused;
			video?.pause();
		}
		if (drag.moved && video && duration) video.currentTime = f * duration;
	}
	function barUp(e) {
		if (!drag) return;
		const d = drag;
		drag = null;
		if (d.playing) video?.play().catch(() => {});
		if (d.moved) {
			cut(Math.min(d.from, d.to), Math.max(d.from, d.to), d.resizing);
			if (tracked) track('action', d.resizing ? 'lapse.cut.trim' : 'lapse.cut.drag');
		} else if (d.resizing) {
			// Pressed on an edge and let go: nothing.
		} else if (d.on) {
			const c = mine.find((x) => x.id === d.on);
			if (c) uncut(c);
			hovered = null;
			if (tracked) track('action', 'lapse.cut.unclick');
		} else if (video && duration) {
			const f = snapFraction(along(e, e.currentTarget), e.currentTarget.getBoundingClientRect().width);
			video.currentTime = f * duration;
		}
	}

	function show(id) {
		if (!id || id === shown.id) return;
		mark = null;
		hoverCat = null;
		resume = !!video && !video.paused;
		failed = false;
		current = 0;
		duration = 0;
		picked = id;
		if (tracked) track('action', 'lapse.switch');
	}
	function loaded() {
		video.playbackRate = speed;
		if (resume) video.play().catch(() => {});
		resume = false;
	}

	function toggleFullscreen() {
		if (document.fullscreenElement) document.exitFullscreen();
		else box?.requestFullscreen().catch(() => {});
	}
	function fullscreenChanged() {
		const was = fullscreen;
		const el = document.fullscreenElement;
		if (video && el === video) {
			// The browser's own fullscreen, video only. Opened over the
			// player's, stepping back out of it lands in the player's again.
			if (was) document.exitFullscreen();
			return;
		}
		fullscreen = !!box && el === box;
		// Out of fullscreen: the list below opens the one being watched.
		if (was && !fullscreen && picked) {
			const id = picked;
			picked = null;
			if (id !== timelapse.id) onpick?.(id);
		}
	}
	function keys(e) {
		if (!fullscreen || e.target.closest?.('select')) return;
		if (e.key === 'PageDown' || e.key === ']') show(list[at + 1]?.id);
		else if (e.key === 'PageUp' || e.key === '[') show(list[at - 1]?.id);
		else return;
		e.preventDefault();
	}
</script>

<svelte:document onfullscreenchange={fullscreenChanged} onkeydown={keys} />

<div class="player" class:fullscreen bind:this={box}>
	{#if fullscreen}
		<div class="fs-bar">
			{#if list.length > 1}
				<button type="button" class="nav" disabled={at <= 0} onclick={() => show(list[at - 1]?.id)} title="Previous recording ([ or Page Up)" data-track="lapse.previous">‹ Previous</button>
				<select aria-label="Recording" value={shown.id} onchange={(e) => show(e.currentTarget.value)}>
					{#each list as t, n (t.id)}
						<option value={t.id}>{n + 1} of {list.length}: {t.name || 'Untitled'} · {hours(t.seconds)}{t.earlier ? ' (earlier ship)' : ''}</option>
					{/each}
				</select>
				<button type="button" class="nav" disabled={at < 0 || at >= list.length - 1} onclick={() => show(list[at + 1]?.id)} title="Next recording (] or Page Down)" data-track="lapse.next">Next ›</button>
			{:else}
				<strong class="name">{shown.name || 'Untitled'}</strong>
			{/if}
			<button type="button" class="nav exit" onclick={toggleFullscreen}>Exit fullscreen</button>
		</div>
	{/if}
	{#if shown.blocker}
		<p class="callout warn small">Lapse's staff withheld this timelapse: {shown.blocker}</p>
	{/if}
	{#if !shown.playback_url}
		<p class="small muted">Still rendering on Lapse. <a href={shown.url} target="_blank" rel="noreferrer" data-track="lapse.open">Open it on Lapse</a></p>
	{:else if failed}
		<p class="small muted">The video didn't load. <a href={shown.url} target="_blank" rel="noreferrer" data-track="lapse.open">Watch it on Lapse</a></p>
	{:else}
		<!-- svelte-ignore a11y_media_has_caption -->
		<video bind:this={video} src={shown.playback_url} poster={shown.thumbnail_url || undefined} controls controlslist="nofullscreen" preload="metadata"
			bind:currentTime={current} bind:duration onloadedmetadata={loaded} onerror={() => (failed = true)}
			onplay={() => tracked && track('action', 'lapse.play')}></video>
		<div class="controls small">
			<span class="when" aria-live="off">
				{#if scale}{clock(realAt)} in, of {clock(shown.seconds)}{:else}{clock(shown.seconds)} tracked{/if}
			</span>
			<span class="speeds" role="group" aria-label="Speed">
				{#each SPEEDS as s (s)}
					<button type="button" class="speed" aria-pressed={speed === s} onclick={() => setSpeed(s)} data-track="lapse.speed">{s}×</button>
				{/each}
				<button type="button" class="speed" onclick={toggleFullscreen} data-track="lapse.fullscreen" title={list.length > 1 ? 'Fullscreen, with the other recordings a click away' : 'Fullscreen'}>{fullscreen ? 'Exit fullscreen' : 'Fullscreen'}</button>
			</span>
		</div>
	{/if}
	{#if cutting}
		<div class="cuts small">
			<!-- The recording in real time: cut stretches in red, where it's at in
			     white. A mouse drags out cuts here; the buttons and the list below do
			     the same from the keyboard. -->
			<div class="scrubbers">
				<!-- svelte-ignore a11y_no_static_element_interactions -->
				<div class="bar" class:no-content={!poirotEnabled} class:dragging={!!drag} class:resizing={!!drag?.resizing} onpointerdown={barDown} onpointermove={barMove} onpointerup={barUp} onpointercancel={() => {
						if (drag?.playing) video?.play().catch(() => {});
						drag = null;
					}}
					title={hovered ? '' : 'Drag across to cut that time; click to jump there'}>
					{#each mine as c (c.id)}
						<span class="cut" class:deflated={c.percent != null} class:hover={hovered === c.id && !drag} class:hidden={dragged && drag.resizing === c} data-cut={c.id} style:left={pct(c.from)} style:width={`calc(${pct(c.to)} - ${pct(c.from)})`}
							onpointerenter={() => (hovered = c.id)} onpointerleave={() => hovered === c.id && (hovered = null)}
							title="{clock(c.from)}–{clock(c.to)} {c.percent != null ? `deflated ${c.percent}%` : 'cut'}{c.reason ? `: ${c.reason}` : ''}. Click to put it back."><span class="edge" data-edge="from" title="Drag to move where this cut starts"></span><span class="x" aria-hidden="true">×</span><span class="edge" data-edge="to" title="Drag to move where this cut ends"></span></span>
					{/each}
					{#if dragged}<span class="cut marking" style:left={pct(Math.min(drag.from, drag.to))} style:width={`calc(${pct(Math.max(drag.from, drag.to))} - ${pct(Math.min(drag.from, drag.to))})`}></span>{/if}
					{#if mark !== null}
						<span class="cut marking" style:left={pct(Math.min(mark, realAt))} style:width={`calc(${pct(Math.max(mark, realAt))} - ${pct(Math.min(mark, realAt))})`}></span>
						<span class="marker" style:left={pct(mark)} title={`Cut starts here (${clock(mark)})`}></span>
					{/if}
					{#if scale}<span class="at" style:left={pct(realAt)}></span>{/if}
				</div>
				{#if poirotEnabled}
					<!-- svelte-ignore a11y_no_static_element_interactions -->
					<div
						class="cat-strip"
						class:loading={!poirotLoaded}
						class:scrubbing={scrubDrag}
						role="group"
						aria-label={poirotLoaded ? 'Poirot screen categories. Click or drag to seek.' : 'Loading Poirot screen categories'}
						onpointerdown={contentDown}
						onpointermove={contentMove}
						onpointerup={contentUp}
						onpointercancel={contentUp}
					>
						{#if !poirotLoaded}
							<span class="skeleton" aria-hidden="true"></span>
						{:else}
							{#each categories as c, i (c.key)}
								<!-- svelte-ignore a11y_no_static_element_interactions -->
								<span
									class="cat cat-{labelColor(c.category)}"
									class:hover={hoverCat === i}
									data-cat-key={c.key}
									style:left={`${c.left}%`}
									style:width={`${c.width}%`}
									title={`${words(c.category)} · ${stamp(categoryRealSeconds(c.start))}–${stamp(categoryRealSeconds(c.end))} · Double-click to mark for deflation`}
									onpointerenter={() => (hoverCat = i)}
									onpointerleave={() => hoverCat === i && (hoverCat = null)}
								></span>
							{/each}
						{/if}
					</div>
				{/if}
			</div>
			<div class="hint-row">
				{#if dragged}
					<span class="hint">{drag.resizing ? 'Moving the cut to' : 'Cutting'} {clock(Math.min(drag.from, drag.to))}–{clock(Math.max(drag.from, drag.to))} ({clock(Math.abs(drag.to - drag.from))}): let go to {drag.resizing ? 'keep it there' : 'cut it'}.</span>
				{:else if hovered && mine.some((c) => c.id === hovered)}
					{@const c = mine.find((x) => x.id === hovered)}
					<span class="hint">{clock(c.from)}–{clock(c.to)} cut ({clock(c.to - c.from)}). Drag its edges to move them; click it to put the time back.</span>
				{:else if hoverCat !== null && categories[hoverCat]}
					{@const c = categories[hoverCat]}
					<span class="cat-tip" style:left={`${tipLeft(c)}%`}>{words(c.category)} · {stamp(categoryRealSeconds(c.start))}–{stamp(categoryRealSeconds(c.end))}</span>
				{:else if mark !== null}
					<span class="hint">Cut starts at <strong>{clock(mark)}</strong>. Play or skip to where it ends, then click “Cut to here”.</span>
				{/if}
			</div>
			<div class="cut-actions">
				{#if mark === null}
					<button type="button" class="speed" disabled={!scale} onclick={() => (mark = Math.min(realAt, shown.seconds))} data-track="lapse.cut.start" title="Mark where the time to cut starts, then play or skip to where it ends">Cut from here</button>
					<button type="button" class="speed" onclick={() => cut(0, shown.seconds)} data-track="lapse.cut.whole">Cut all of it</button>
					<button type="button" class="speed" disabled={!listed.length} onclick={() => oncuts?.(cuts.filter((c) => c.lapse_id !== shown.id))} data-track="lapse.cut.clear" title="Put back all the time cut from this recording">Clear cuts</button>
					<label class="estimate" title="Not worth marking every stretch? Estimate how many hours of this timelapse weren't real work (idle, a tutorial, another project) and put that here instead: it comes off the hours like a cut.">
						Add an overall deflation:
						<input type="number" min="0" step="0.25" max={toH(Math.max(0, shown.seconds - marked))} value={estimate ? toH(estimate.seconds) : ''} placeholder="0"
							onchange={(e) => setEstimate(e.currentTarget.value)} data-track="lapse.cut.estimate" aria-label="Overall deflation of this timelapse, in hours" />
						h
					</label>
				{:else}
					<span>Cutting from {clock(mark)}…</span>
					<button type="button" class="speed" disabled={Math.abs(realAt - mark) < 60} onclick={endCut} data-track="lapse.cut.end">Cut to here ({clock(Math.abs(realAt - mark))})</button>
					<button type="button" class="speed" onclick={() => (mark = null)}>Cancel</button>
				{/if}
				<span class="muted">Drag across the bar to cut, and a cut's edges to trim it; click a cut to put it back. Cuts come off the hours.</span>
			</div>
			{#if listed.length}
				<ul class="cut-list">
					{#each listed as c (c.id)}
						{@const what = c.estimate ? 'the overall deflation' : `the cut from ${clock(c.from)} to ${clock(c.to)}`}
						<li>
							<span class="span">{c.estimate ? 'Overall' : `${clock(c.from)}–${clock(c.to)}`} · <strong>{clock(cutSeconds(c))}</strong></span>
							<input type="text" aria-label="Why {what}" placeholder="Why? (idle, a tutorial, another project…)" value={c.reason}
								onchange={(e) => reword(c, e.currentTarget.value.trim())} data-track="lapse.cut.reason" />
							<button type="button" class="speed" onclick={() => uncut(c)} data-track="lapse.cut.remove" aria-label="Remove {what}">Remove</button>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	{/if}
</div>

<style>
	.player { display: flex; flex-direction: column; gap: 6px; }
	video { width: 100%; max-height: 420px; border-radius: 8px; background: #000; }
	.controls { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
	.when { font-variant-numeric: tabular-nums; color: var(--muted); }
	.speeds { display: flex; gap: 4px; flex-wrap: wrap; }
	.speed { padding: 2px 8px; border-radius: 6px; border: 1px solid var(--deep); background: transparent; color: inherit; font: inherit; cursor: pointer; }
	.speed[aria-pressed='true'] { background: var(--navy); border-color: currentColor; }
	.speed:disabled { opacity: 0.45; cursor: default; }

	.cuts { display: flex; flex-direction: column; gap: 6px; }
	.scrubbers { display: flex; flex-direction: column; min-width: 0; }
	.bar { position: relative; height: 22px; border-radius: 6px 6px 0 0; background: var(--deep); cursor: crosshair; overflow: hidden; touch-action: none; user-select: none; }
	.bar.no-content { border-radius: 6px; }
	.bar .cut { position: absolute; top: 0; bottom: 0; display: flex; align-items: center; justify-content: center; background: var(--danger); cursor: pointer; }
	.bar .cut.deflated { background: repeating-linear-gradient(-45deg, var(--warn) 0 4px, color-mix(in srgb, var(--warn) 55%, transparent) 4px 8px); }
	.bar.dragging .cut { cursor: crosshair; }
	.bar .cut .x { display: none; position: relative; z-index: 2; font-size: 18px; font-weight: 700; line-height: 1; color: #fff; text-shadow: 0 0 3px rgb(0 0 0 / 0.6); }
	.bar .cut.hover { background: color-mix(in srgb, var(--danger) 55%, transparent); outline: 2px solid var(--danger); outline-offset: -2px; }
	.bar .cut.hover .x { display: block; }
	.bar .cut.hidden { visibility: hidden; }
	/* The edges, like a video editor's trim handles, but narrow enough that
	   a short cut keeps a middle to click and remove. */
	.bar .cut .edge { position: absolute; top: 0; bottom: 0; width: min(6px, 28%); cursor: ew-resize; background: rgb(0 0 0 / 0.25); }
	.bar .cut .edge[data-edge='from'] { left: 0; border-left: 2px solid #fff; }
	.bar .cut .edge[data-edge='to'] { right: 0; border-right: 2px solid #fff; }
	.bar .cut:not(.hover) .edge { background: transparent; border-color: rgb(255 255 255 / 0.45); }
	.bar.dragging .cut .edge { cursor: inherit; }
	.bar.resizing, .bar.resizing .cut, .bar.resizing .cut .edge { cursor: ew-resize; }
	.bar .cut.marking { opacity: 0.55; pointer-events: none; background: repeating-linear-gradient(-45deg, var(--danger) 0 4px, color-mix(in srgb, var(--danger) 55%, transparent) 4px 8px); }
	.bar .marker { position: absolute; top: 0; bottom: 0; width: 0; border-left: 2px solid var(--new); box-shadow: 0 0 0 1px rgb(0 0 0 / 0.35); pointer-events: none; z-index: 3; }
	.bar .marker::after { content: '▼'; position: absolute; top: -1px; left: -4px; font-size: 8px; line-height: 1; color: var(--new); }
	.bar .at { pointer-events: none; }
	.cat-strip { position: relative; height: 14px; border-radius: 0 0 6px 6px; background: var(--deep); cursor: crosshair; overflow: hidden; touch-action: none; user-select: none; }
	.cat-strip.scrubbing { cursor: ew-resize; }
	.cat { position: absolute; top: 0; bottom: 0; cursor: inherit; opacity: 0.85; transition: opacity 0.12s ease, filter 0.12s ease; }
	.cat:hover, .cat.hover { opacity: 1; filter: brightness(1.3); outline: 2px solid var(--text); outline-offset: -1px; z-index: 2; }
	.cat-red { background: var(--danger); }
	.cat-amber { background: var(--warn); }
	.cat-violet { background: #b58cf2; }
	.cat-sky { background: var(--info); }
	.cat-emerald { background: var(--good); }
	.skeleton { position: absolute; inset: 0; background: linear-gradient(100deg, var(--deep) 20%, color-mix(in srgb, var(--deep) 65%, #fff) 45%, var(--deep) 70%); background-size: 200% 100%; animation: cat-skeleton 1.2s ease-in-out infinite; }
	@keyframes cat-skeleton { from { background-position: 200% 0; } to { background-position: -200% 0; } }
	@media (prefers-reduced-motion: reduce) { .skeleton { animation: none; } }
	.hint-row { position: relative; min-height: 1.4em; }
	.hint { color: var(--muted); font-variant-numeric: tabular-nums; }
	.hint strong { font-weight: 500; color: var(--text); }
	.cat-tip { position: absolute; top: 0; transform: translateX(-50%); padding: 0 6px; border-radius: 4px; background: var(--deepest); color: var(--text); white-space: nowrap; pointer-events: none; font-variant-numeric: tabular-nums; transition: left 0.08s linear; z-index: 3; }
	.bar .at { position: absolute; top: 0; bottom: 0; width: 2px; margin-left: -1px; background: #f1eee8; }
	.cut-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
	.cut-actions .muted { margin-left: auto; }
	.estimate { display: inline-flex; align-items: center; gap: 4px; cursor: help; }
	.estimate input { width: 5em; padding: 2px 6px; border-radius: 6px; border: 1px solid var(--deep); background: transparent; color: inherit; font: inherit; }
	.player.fullscreen .estimate input { border-color: rgb(255 255 255 / 0.3); }
	.cut-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
	.cut-list li { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 8px; align-items: center; }
	.cut-list .span { font-variant-numeric: tabular-nums; white-space: nowrap; }
	.cut-list input { min-width: 0; padding: 2px 8px; border-radius: 6px; border: 1px solid var(--deep); background: transparent; color: inherit; font: inherit; }
	.player.fullscreen .bar { background: rgb(255 255 255 / 0.2); }
	.player.fullscreen .cat-strip { background: rgb(255 255 255 / 0.2); }
	.player.fullscreen .cut-list input { border-color: rgb(255 255 255 / 0.3); }

	/* Fullscreen: black, the video as big as it goes, the switcher on top. */
	.player.fullscreen { padding: 12px 16px; gap: 10px; background: #000; color: #f1eee8; --muted: #b9b3a8; }
	.player.fullscreen video { flex: 1 1 0; min-height: 0; max-height: none; height: 100%; border-radius: 0; object-fit: contain; }
	.player.fullscreen .speed { border-color: rgb(255 255 255 / 0.3); }
	.player.fullscreen .speed[aria-pressed='true'] { background: rgb(255 255 255 / 0.2); border-color: #f1eee8; }
	.player.fullscreen a { color: inherit; }
	.fs-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
	.fs-bar select { flex: 0 1 34em; min-width: 0; padding: 4px 10px; border-radius: 6px; border: 1px solid rgb(255 255 255 / 0.3); background: #1b1b1b; color: inherit; font: inherit; }
	.fs-bar .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.nav { padding: 4px 12px; border-radius: 6px; border: 1px solid rgb(255 255 255 / 0.3); background: transparent; color: inherit; font: inherit; cursor: pointer; white-space: nowrap; }
	.nav:hover:not(:disabled) { background: rgb(255 255 255 / 0.12); }
	.nav:disabled { opacity: 0.4; cursor: default; }
	.exit { margin-left: auto; }
</style>
