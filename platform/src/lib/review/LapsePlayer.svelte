<script>
	// One Lapse timelapse, played here rather than on Lapse (whose pages
	// can't be framed), like Fabricate's player: speeds, and the position in
	// real time, since a minute of video can be an hour of work. Lapse's
	// videos are plain MP4 files.
	import { track } from '#lib/usage.js';

	// tracked: count plays in staff usage (lib/usage.js). Only reviewer pages
	// set it: participants are never tracked.
	let { timelapse, tracked = false } = $props();
	const SPEEDS = [0.5, 1, 1.5, 2, 4];

	let video = $state();
	let speed = $state(1);
	let current = $state(0);
	let duration = $state(0);
	let failed = $state(false);

	// Real time per second of video: how long it tracked over how long the
	// video is.
	const scale = $derived(duration > 0 ? timelapse.seconds / duration : 0);
	const realAt = $derived(Math.round(current * scale));

	function setSpeed(s) {
		speed = s;
		if (video) video.playbackRate = s;
	}
	function clock(seconds) {
		const h = Math.floor(seconds / 3600), m = Math.floor((seconds % 3600) / 60);
		return h ? `${h}h ${String(m).padStart(2, '0')}m` : `${m}m`;
	}
</script>

<div class="player">
	{#if timelapse.blocker}
		<p class="callout warn small">Lapse's staff withheld this timelapse: {timelapse.blocker}</p>
	{/if}
	{#if !timelapse.playback_url}
		<p class="small muted">Still rendering on Lapse. <a href={timelapse.url} target="_blank" rel="noreferrer" data-track="lapse.open">Open it on Lapse</a></p>
	{:else if failed}
		<p class="small muted">The video didn't load. <a href={timelapse.url} target="_blank" rel="noreferrer" data-track="lapse.open">Watch it on Lapse</a></p>
	{:else}
		<!-- svelte-ignore a11y_media_has_caption -->
		<video bind:this={video} src={timelapse.playback_url} poster={timelapse.thumbnail_url || undefined} controls preload="metadata"
			bind:currentTime={current} bind:duration onloadedmetadata={() => (video.playbackRate = speed)} onerror={() => (failed = true)}
			onplay={() => tracked && track('action', 'lapse.play')}></video>
		<div class="controls small">
			<span class="when" aria-live="off">
				{#if scale}{clock(realAt)} in, of {clock(timelapse.seconds)}{:else}{clock(timelapse.seconds)} tracked{/if}
			</span>
			<span class="speeds" role="group" aria-label="Speed">
				{#each SPEEDS as s (s)}
					<button type="button" class="speed" aria-pressed={speed === s} onclick={() => setSpeed(s)} data-track="lapse.speed">{s}×</button>
				{/each}
			</span>
		</div>
	{/if}
</div>

<style>
	.player { display: flex; flex-direction: column; gap: 6px; }
	video { width: 100%; max-height: 420px; border-radius: 8px; background: #000; }
	.controls { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
	.when { font-variant-numeric: tabular-nums; color: var(--muted); }
	.speeds { display: flex; gap: 4px; }
	.speed { padding: 2px 8px; border-radius: 6px; border: 1px solid var(--deep); background: transparent; color: inherit; font: inherit; cursor: pointer; }
	.speed[aria-pressed='true'] { background: var(--navy); border-color: currentColor; }
</style>
