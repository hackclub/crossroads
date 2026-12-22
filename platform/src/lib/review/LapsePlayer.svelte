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
	import { hours } from '#lib/format.js';
	import { track } from '#lib/usage.js';

	// tracked: count plays in staff usage (lib/usage.js). Only reviewer pages
	// set it: participants are never tracked.
	// list: every recording that can be switched to in fullscreen, in order.
	// onpick(id): leaving fullscreen on a different one than timelapse.
	let { timelapse, tracked = false, list = [], onpick } = $props();
	const SPEEDS = [0.5, 1, 1.5, 2, 4];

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

	// Real time per second of video: how long it tracked over how long the
	// video is.
	const scale = $derived(duration > 0 ? shown.seconds / duration : 0);
	const realAt = $derived(Math.round(current * scale));

	function setSpeed(s) {
		speed = s;
		if (video) video.playbackRate = s;
	}
	function clock(seconds) {
		const h = Math.floor(seconds / 3600), m = Math.floor((seconds % 3600) / 60);
		return h ? `${h}h ${String(m).padStart(2, '0')}m` : `${m}m`;
	}

	function show(id) {
		if (!id || id === shown.id) return;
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
</div>

<style>
	.player { display: flex; flex-direction: column; gap: 6px; }
	video { width: 100%; max-height: 420px; border-radius: 8px; background: #000; }
	.controls { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
	.when { font-variant-numeric: tabular-nums; color: var(--muted); }
	.speeds { display: flex; gap: 4px; flex-wrap: wrap; }
	.speed { padding: 2px 8px; border-radius: 6px; border: 1px solid var(--deep); background: transparent; color: inherit; font: inherit; cursor: pointer; }
	.speed[aria-pressed='true'] { background: var(--navy); border-color: currentColor; }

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
