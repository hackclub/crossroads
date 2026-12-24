<script>
	// The frost, as a filter, for things that move (the trains, and the
	// postcards that ride with them). Under the page's frost (app.css, "The
	// frost") they'd slide about under ice that stays still; with this they
	// carry their own, so it moves with them, and they sit above the page's.
	//
	// The same sum as the page's frost: the texture over the element, set to
	// Difference, then cut to the element's own shape, so the gaps between
	// cars stay see-through. Two regions: #ice keeps to the element's box
	// (for long strips, where a bigger one costs), #ice-wide allows half as
	// much again either side, for stamps and tags that stick out. And
	// #ice-still, always all the way on, whatever the page's frost is doing:
	// Home's notice, so it's the same in either theme (FrostEvent.svelte).
	//
	// On the visit the frost first comes it fades in with the page's: the
	// last step mixes the frosted element with the plain one, k2 to k3, the
	// same sum as the page's frost layer at that opacity. Each frame it takes
	// the page frost's opacity as it is, rather than keeping time itself
	// (Chrome holds an SVG's own animations till the page has loaded, which
	// can be well after the frost started coming).
	import ice from './assets/ice/frost.webp';

	// fading: the page's frost is fading in or out (the first time it comes,
	// or the theme being changed), and these follow it.
	let { fading = false } = $props();

	// svelte-ignore state_referenced_locally
	let amount = $state(fading ? 0 : 1);
	let svg;

	$effect(() => {
		if (!fading) return;
		const layer = svg.parentElement.querySelector(':scope > .frost');
		if (!layer) return;
		const started = performance.now();
		let frame;
		const follow = () => {
			const moving = layer.getAnimations().some((a) => a.playState === 'running' || a.playState === 'pending');
			amount = +getComputedStyle(layer).opacity;
			// Done once its fade has finished (or never ran, with reduced
			// motion): all the way in, or all the way out.
			if ((!moving && performance.now() - started > 200) || performance.now() - started > 8000) return (amount = Math.round(amount));
			frame = requestAnimationFrame(follow);
		};
		frame = requestAnimationFrame(follow);
		return () => cancelAnimationFrame(frame);
	});
</script>

<svg class="ice-defs" bind:this={svg} aria-hidden="true" focusable="false" width="0" height="0">
	{#each [['ice', '0%', '100%', amount], ['ice-wide', '-50%', '200%', amount], ['ice-still', '-10%', '120%', 1]] as [id, at, size, k] (id)}
		<filter {id} x={at} y={at} width={size} height={size} color-interpolation-filters="sRGB" primitiveUnits="userSpaceOnUse">
			<!-- The texture, at the page frost's size (803 × 1205), tiled from the element's corner. -->
			<feImage href={ice} x="0" y="0" width="803" height="1205" preserveAspectRatio="none" result="tile" />
			<feTile in="tile" result="ice" />
			<feBlend in="SourceGraphic" in2="ice" mode="difference" result="frosted" />
			<feComposite in="frosted" in2="SourceAlpha" operator="in" result="cut" />
			<feComposite in="cut" in2="SourceGraphic" operator="arithmetic" k1="0" k2={k} k3={1 - k} k4="0" />
		</filter>
	{/each}
</svg>

<style>
	/* Out of the way, but not display: none, or Firefox won't use its filters. */
	.ice-defs { position: absolute; width: 0; height: 0; overflow: hidden; pointer-events: none; }
</style>
