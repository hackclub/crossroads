<script>
	// Dev mode only: buttons under the frost notice on Home to play the
	// frost through (POST /dev/frost, backend api/devfrost.go). They change
	// the database this dev backend runs on, as real ships and embers would.
	import { onMount } from 'svelte';
	import { devFrost, isDevMode } from './api.js';
	import { frost } from './frost.svelte.js';
	import { notice, setPlanks } from './frostnotice/style.svelte.js';

	let dev = $state(false);
	// Hidden, to see the notice as participants will: only a small chip in
	// the corner of the screen stays, to bring the buttons back.
	const HIDE = 'crossroads:frost-tests-hidden';
	let hidden = $state(localStorage.getItem(HIDE) === '1');
	function hide(on) {
		hidden = on;
		localStorage.setItem(HIDE, on ? '1' : '0');
	}
	let busy = $state(false);
	let problem = $state('');
	onMount(() => {
		isDevMode().then((d) => (dev = d));
	});

	// The chip lives on the page's body, so it stays in the screen's corner
	// even when the notice carries a frost filter of its own (a filter makes
	// fixed things inside it stick to it instead).
	function toBody(node) {
		document.body.appendChild(node);
		return { destroy: () => node.remove() };
	}

	async function go(body) {
		busy = true;
		problem = '';
		try {
			frost.goal = await devFrost(body);
		} catch (err) {
			problem = err.message;
		} finally {
			busy = false;
		}
	}
</script>

{#if dev && hidden}
	<button class="reveal" use:toBody onclick={() => hide(false)}>Show frost tests</button>
{:else if dev}
	<div class="dev" role="group" aria-label="Frost test buttons (dev mode)">
		<p class="small"><strong>Test (dev mode):</strong></p>
		<button class="btn small ghost" disabled={busy} onclick={() => go({ action: 'ship', hours: 10 })}>I ship 10h</button>
		<button class="btn small ghost" disabled={busy} onclick={() => go({ action: 'others', hours: 300 })}>Others lay 300h of embers</button>
		<button class="btn small ghost" disabled={busy} onclick={() => go({ action: 'others', hours: 1500 })}>Others lay 1,500h</button>
		<button class="btn small ghost" disabled={busy} onclick={() => go({ action: 'reset' })}>Put all the ice back</button>
		<button class="btn small ghost hide" onclick={() => hide(true)}>Hide tests</button>
		{#if problem}<p class="small" role="alert">{problem}</p>{/if}
	</div>
	<div class="dev looks" role="group" aria-label="Notice style (dev mode)">
		<p class="small"><strong>Style:</strong></p>
		<button class="btn small ghost" aria-pressed={notice.planks} onclick={() => setPlanks(!notice.planks)}>Wooden planks</button>
	</div>
{/if}

<style>
	.dev {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 10px;
		padding-top: 20px;
		border-top: 2px dashed rgb(255 255 255 / 0.3);
	}
	.dev p { margin: 0; }
	.hide { margin-left: auto; }
	/* Above the frost (z-index 16), so it keeps its own colours and
	   doesn't read as part of the notice. */
	.reveal {
		position: fixed;
		right: 14px;
		bottom: 14px;
		z-index: 21;
		padding: 5px 12px;
		border: 1px solid rgb(255 255 255 / 0.4);
		border-radius: 999px;
		background: rgb(0 0 0 / 0.75);
		color: #fff;
		font: 16px 'Crimson Pro', Georgia, serif;
		cursor: pointer;
	}
	.reveal:hover { background: #000; }
	.looks { padding-top: 0; border-top: 0; }
	.looks [aria-pressed='true'] { background: #fff; color: #000; }
</style>
