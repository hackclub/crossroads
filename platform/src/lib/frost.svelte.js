// The frost: December's community event (GET /api/frost; backend
// api/frost.go). When it comes the whole site ices over: a frost texture
// set to Difference covers every page but the review workspace, over the
// Figma's "Home (ice)" backdrop (the layout and app.css's "The frost"),
// and Home has its notice above the train (FrostEvent.svelte).
//
// frost.here: it has come. frost.arriving: it's coming in now, so it fades
// in rather than being there at once. That happens once per person, the
// first time they open the site after it comes: it shows as it always does
// for a moment, then the frost comes over it, then Home's notice rises
// (and the same if it comes while they're looking). After that it's there
// from the first paint. frost.known: whether it's here is settled (they've
// seen it before, or GET /api/frost has answered or failed).
// frost.goal: the last answer. At its ends_at the frost goes again by
// itself, even on a page left open, and the site is as it was.
// frost.theme: 'frost', or 'usual' if they've switched the icy look off
// (the "Change theme" button); the event and its notice carry on either way.
// Changing it fades the frost in (arriving) or out (leaving) over
// frost.fadeMs, a shorter fade than its first coming.
import { get } from './api.js';

const SEEN = 'crossroads:frost'; // localStorage: the start they've watched arrive
const ENDS = 'crossroads:frost-ends'; // localStorage: when that frost goes again
const THEME = 'crossroads:frost-theme'; // localStorage: 'usual' if switched off

export const ARRIVAL_MS = 6000; // how long the frost takes to settle, the first time
const THEME_FADE_MS = 2500; // and how long when the theme's changed

export const frost = $state({
	here: false,
	arriving: false,
	leaving: false,
	fadeMs: ARRIVAL_MS,
	known: false,
	goal: null,
	theme: typeof localStorage !== 'undefined' && localStorage.getItem(THEME) === 'usual' ? 'usual' : 'frost'
});

let fadeTimer;
export function changeTheme() {
	if (frost.arriving || frost.leaving) return; // one fade at a time
	const to = frost.theme === 'usual' ? 'frost' : 'usual';
	localStorage.setItem(THEME, to);
	clearTimeout(fadeTimer);
	if (still()) {
		frost.theme = to;
		return;
	}
	frost.fadeMs = THEME_FADE_MS;
	if (to === 'frost') {
		frost.arriving = true;
		frost.theme = to;
		fadeTimer = setTimeout(() => (frost.arriving = false), THEME_FADE_MS + 500);
	} else {
		frost.leaving = true;
		fadeTimer = setTimeout(() => {
			frost.theme = to;
			frost.leaving = false;
		}, THEME_FADE_MS);
	}
}

const HOLD_MS = 1000; // how long the site shows as it always does, first

const DAY = 24 * 3600 * 1000;
const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

let timer;
let endTimer;
let skew = 0; // the server's clock minus ours
let opened = 0; // when the site was opened (performance.now())

// Called once from the layout, as the site opens. If they've seen it come
// before, it's there before the server answers; the answer turns it off
// again if it's been called off.
export function loadFrost() {
	opened = performance.now();
	const seen = localStorage.getItem(SEEN);
	const ends = localStorage.getItem(ENDS);
	if (seen && Date.parse(seen) <= Date.now() && !(ends && Date.parse(ends) <= Date.now())) frost.here = frost.known = true;
	return refreshFrost();
}

// Asks the server again (Home does every minute while its notice shows).
export function refreshFrost() {
	return get('/frost')
		.then(apply)
		.catch(() => (frost.known = true)); // the site works without it
}

function apply(goal) {
	frost.goal = goal;
	clearTimeout(timer);
	if (!goal.starts_at) {
		frost.here = frost.arriving = false;
		frost.known = true;
		return;
	}
	skew = Date.parse(goal.now) - Date.now();
	// Over: gone, and the site as it was before it came.
	const left = Date.parse(goal.ends_at) - (Date.now() + skew);
	localStorage.setItem(ENDS, goal.ends_at);
	clearTimeout(endTimer);
	if (left <= 0) {
		frost.here = frost.arriving = false;
		frost.known = true;
		return;
	}
	if (left < 2 ** 31) endTimer = setTimeout(() => (frost.here = frost.arriving = false), left);
	const wait = Date.parse(goal.starts_at) - (Date.now() + skew);
	if (wait > 0) {
		// Not yet. If it's coming today, it comes in while they watch.
		frost.here = false;
		frost.known = true;
		if (wait < DAY) timer = setTimeout(arrive, wait);
		return;
	}
	if (frost.here) return;
	// Here already, and new to them: once the site has shown as it always
	// does for a moment.
	const first = localStorage.getItem(SEEN) !== goal.starts_at && !still();
	timer = setTimeout(arrive, first ? Math.max(0, opened + HOLD_MS - performance.now()) : 0);
}

function arrive() {
	if (frost.here) return;
	const start = frost.goal.starts_at;
	frost.arriving = localStorage.getItem(SEEN) !== start && !still();
	frost.fadeMs = ARRIVAL_MS;
	frost.here = frost.known = true;
	localStorage.setItem(SEEN, start);
	if (frost.arriving) setTimeout(() => (frost.arriving = false), ARRIVAL_MS + 4000);
}
