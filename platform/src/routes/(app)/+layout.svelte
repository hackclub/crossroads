<script>
	// Every page in (app) needs someone signed in.
	import { onMount, untrack } from 'svelte';
	import { goto, beforeNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { session, refresh } from '#lib/session.svelte.js';
	import TopBar from '#lib/TopBar.svelte';
	import DevPanel from '#lib/DevPanel.svelte';
	import LandingPagePrompt from '#lib/LandingPagePrompt.svelte';
	import PublicProfilesPrompt from '#lib/PublicProfilesPrompt.svelte';
	import RailTrain from '#lib/RailTrain.svelte';
	import FrostEvent from '#lib/FrostEvent.svelte';
	import FrostFilter from '#lib/FrostFilter.svelte';
	import { frost, loadFrost, changeTheme } from '#lib/frost.svelte.js';
	import { watchFrostText } from '#lib/frostText.js';
	import { rail, STATIONS } from '#lib/rail.svelte.js';
	import { getAhead } from '#lib/ahead.js';

	let { children } = $props();
	let error = $state('');
	// Home, Shop and Boxes share one long train (see RailTrain.svelte).
	const station = $derived(STATIONS.includes(page.url.pathname) ? page.url.pathname : null);
	// Reviewing a ship takes the whole window: the page has its own slim bar
	// instead of the site's.
	const reviewing = $derived(page.route.id === '/(app)/review/[id]');
	// Once the frost has come (frost.svelte.js), every page but the review
	// workspace is iced over, as the Figma's "Home (ice)", unless they've
	// changed back to the usual theme. Reviewers there need to see projects
	// as they are.
	const iced = $derived(frost.here && !reviewing && frost.theme === 'frost');
	// The words straight on the photo turn round with it (frostText.js).
	let shell = $state();
	$effect(() => {
		if (!iced || !shell) return;
		return watchFrostText(shell, { arrivingMs: untrack(() => (frost.arriving ? frost.fadeMs : 0)) });
	});

	// From the first move between pages on, the train rolls in when it appears.
	beforeNavigate(() => {
		rail.traveled = true;
	});

	// Fetch a page's data as its link is pointed at, and follow the top bar's
	// and project rows' links on the press (see ahead.js).
	onMount(getAhead);
	onMount(loadFrost);

	onMount(async () => {
		try {
			if (!(await refresh())) goto('/signin?next=' + encodeURIComponent(page.url.pathname), { replace: true });
		} catch (e) {
			error = e.message;
		}
	});
</script>

<div
	class="app-shell"
	bind:this={shell}
	class:frosted={iced}
	class:arriving={iced && frost.arriving}
	class:leaving={iced && frost.leaving}
	style:--frost-fade="{frost.fadeMs}ms"
>
	{#if error}
		<main class="main"><p class="callout warn">Couldn't reach the backend: {error} Is it running on :8080?</p></main>
	{:else if session.me && reviewing}
		{@render children()}
		<DevPanel onchange={refresh} />
	{:else if !reviewing}
		<!-- The top bar doesn't wait to know who's signed in: it's there as
		     soon as the page is, and fills in its right-hand side after. -->
		<TopBar />
		{#if session.me}
			{#if frost.here}
				<!-- Under the top bar's left end: the icy look, or the usual one.
				     Just a quiet link, so it doesn't compete with the page. -->
				<div class="theme-corner">
					<button class="theme-link" title={frost.theme === 'frost' ? 'Switch to the usual look' : 'Switch back to the frost'} onclick={changeTheme}>
						Change theme
					</button>
				</div>
			{/if}
			<!-- The train is the first thing on Home, Shop and Boxes, at the same
			     place and size on each, so moving between them only slides it.
			     Once the frost has come, its notice opens above it on Home,
			     pushing it down; it stays mounted, folded, on the other two so it
			     can animate. -->
			{#if station && frost.here}<FrostEvent open={station === '/home'} />{/if}
			{#if station}<RailTrain at={station} />{/if}
			<main class="main">
				{@render children()}
			</main>
			<PublicProfilesPrompt />
			<LandingPagePrompt />
			<DevPanel onchange={refresh} />
		{/if}
	{/if}
	<!-- The frost itself (app.css, "The frost"), and the filter that gives
	     things that move a frost of their own (FrostFilter.svelte). -->
	{#if frost.here && !reviewing}<FrostFilter fading={iced && (frost.arriving || frost.leaving)} />{/if}
	{#if iced}<div class="frost" aria-hidden="true"></div>{/if}
</div>

<style>
	/* Takes no room: the button hangs in the corner under the top bar. On a
	   phone there's no corner to spare, so it takes a row of its own. Above
	   Home's notice (z-index 17), which would otherwise lie over it, so it
	   carries its own frost as the trains do (FrostFilter.svelte). */
	.theme-corner { position: relative; z-index: 18; height: 0; }
	:global(.frosted) .theme-link { filter: url(#ice); }
	.theme-link {
		position: absolute;
		top: 6px;
		left: 16px;
		padding: 2px 0;
		border: 0;
		border-radius: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-size: 15px;
		text-decoration: underline;
		text-decoration-thickness: 1px;
		text-underline-offset: 3px;
		opacity: 0.6;
		cursor: pointer;
		transition: opacity 0.15s;
	}
	.theme-link:hover, .theme-link:focus-visible { opacity: 1; }
	@media (max-width: 820px) {
		.theme-corner { height: auto; padding: 6px 16px 0; }
		.theme-link { position: static; }
	}
</style>

