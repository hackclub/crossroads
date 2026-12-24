// Under the frost (app.css, "The frost"), the site's colours turn about
// inside out: a colour c comes out as F − c, F being the frost's own pale
// lavender. The cards were dark with light words and come out pale with dark
// ones, which reads well. But the photo behind them is the other way about
// (it's drawn pale so the frost turns it dark), so the words sitting straight
// on it, the page titles, notes, links and labels between the cards, would
// come out dark on dark.
//
// CSS can't tell those words from the ones on a card (both inherit their
// colour), so this finds them: for each element with words of its own, it
// works out how light what's behind it comes out, from its ancestors'
// backgrounds (see-through ones over whatever's under them) down to a solid
// one, a picture covering it (the boxcars and postcards are pictures), or the
// photo. Where that comes out dark, the words get F − c instead of c, so the
// frost turns them back to what they were, with a shadow that comes out dark. Anything with its
// own background inside them (a button in a line of text, say) gets its own
// colour back, since it would otherwise inherit the flipped one.
//
// Anything marked data-frost-ready already has colours picked for the frost
// (FrostEvent.svelte), and is left as it is. It runs again whenever the
// page's contents change, and undoes itself when the frost goes.

const F = [218, 217, 245];
const SHADOW = '0 1px 3px rgb(218 217 245 / 0.85), 0 0 12px rgb(218 217 245 / 0.55)';

const rgba = (s) => {
	const m = s.match(/[\d.]+/g)?.map(Number) ?? [0, 0, 0, 1];
	return [m[0], m[1], m[2], m[3] ?? 1];
};
// How light a colour comes out under the frost, 0 to 1.
const light = ([r, g, b]) =>
	(0.2126 * Math.abs(F[0] - r) + 0.7152 * Math.abs(F[1] - g) + 0.0722 * Math.abs(F[2] - b)) / 255;
// How light a colour is as drawn, 0 to 1.
const lum = ([r, g, b]) => (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
const PHOTO = 0.12; // the backdrop, under the frost
const PALE = 0.8; // a surface drawn with a texture or a picture, under the frost
// The colour that comes out as s. See-through colours (muted words) are
// mixed with the dark photo first and made solid, since letting the pale
// pre-frost photo through them would come out wrong.
const DARK = [24, 24, 34];
const flip = (s) => {
	const [r, g, b, a] = rgba(s);
	const mix = (c, i) => c * a + DARK[i] * (1 - a);
	return `rgb(${Math.max(0, F[0] - mix(r, 0))} ${Math.max(0, F[1] - mix(g, 1))} ${Math.max(0, F[2] - mix(b, 2))})`;
};

// arriving: the frost is fading in over the next arrivingMs, and the words
// change along with it.
export function watchFrostText(shell, { arrivingMs = 0 } = {}) {
	const until = performance.now() + arrivingMs;
	let changed = [];
	let frame = 0;

	function undo() {
		for (const el of changed) {
			el.style.removeProperty('color');
			el.style.removeProperty('text-shadow');
			el.style.removeProperty('transition');
		}
		changed = [];
	}

	function run() {
		frame = 0;
		undo();
		const styles = new Map();
		const style = (el) => {
			let s = styles.get(el);
			if (!s) styles.set(el, (s = getComputedStyle(el)));
			return s;
		};
		// A picture of n's covering el's middle: the boxcars and postcards.
		const pictured = (n, el) => {
			const box = el.getBoundingClientRect();
			const x = box.left + box.width / 2;
			const y = box.top + box.height / 2;
			for (const c of n.children) {
				if (c.tagName !== 'IMG' || c === el) continue;
				const r = c.getBoundingClientRect();
				if (x >= r.left && x <= r.right && y >= r.top && y <= r.bottom) return true;
			}
			return false;
		};
		// How light what's behind el comes out under the frost, 0 to 1: its
		// ancestors' backgrounds, see-through ones laid over whatever's under
		// them, down to the first solid one or the photo, which comes out dark.
		// Textures and pictures are the site's dark surfaces, which come out
		// pale, unless a tint over them says otherwise.
		const behind = (el) => {
			const layers = [];
			let base = PHOTO;
			for (let n = el; n && n !== shell; n = n.parentElement) {
				const s = style(n);
				const image = s.backgroundImage;
				// Ruled lines and other see-through patterns leave what's under
				// them showing, so they don't count.
				const pattern = image !== 'none' && !image.includes('url(') &&
					(/transparent|rgba\([^)]*,\s*0\)/.test(image));
				if (image !== 'none' && !pattern) {
					// A tint over a texture (the cars' black, the postcards'
					// cream): its top colour over the texture, which is dark.
					const tint = image.match(/rgba?\([^)]*\)/)?.[0];
					const c = tint ? rgba(tint) : null;
					base = c ? light(c) * c[3] + PALE * (1 - c[3]) : PALE;
					break;
				}
				if (pictured(n, el)) {
					base = PALE;
					break;
				}
				const c = rgba(s.backgroundColor);
				if (c[3] >= 0.95) {
					base = light(c);
					break;
				}
				if (c[3] > 0.02) layers.push(c);
			}
			for (let i = layers.length - 1; i >= 0; i--) base = base * (1 - layers[i][3]) + light(layers[i]) * layers[i][3];
			return base;
		};
		// Turned round, the words come out as they were drawn; left alone, as
		// the frost turns them. Whichever stands out more from what's behind
		// them, by a clear margin, so words already readable stay as they are.
		const onPhoto = (el) => {
			const c = rgba(style(el).color);
			const back = behind(el);
			const asIs = Math.abs(light(c) - back);
			const turned = Math.abs(lum(c) - back);
			return turned > asIs + 0.15;
		};

		// Every element with words of its own, and what it looks like now.
		const els = new Set();
		const walk = document.createTreeWalker(shell, NodeFilter.SHOW_TEXT);
		while (walk.nextNode()) {
			const t = walk.currentNode;
			const el = t.parentElement;
			if (el && t.data.trim() && !el.closest('svg, dialog, .frost, [data-frost-ready]') && el.getClientRects().length) els.add(el);
		}
		const plan = [...els].map((el) => ({ el, color: style(el).color, shadow: style(el).textShadow, ice: onPhoto(el) }));

		const iced = new Set(plan.filter((p) => p.ice).map((p) => p.el));
		const under = (el) => {
			for (let n = el.parentElement; n && n !== shell; n = n.parentElement) if (iced.has(n)) return true;
			return false;
		};
		for (const p of plan) {
			if (p.ice) {
				p.el.style.setProperty('color', flip(p.color));
				p.el.style.setProperty('text-shadow', SHADOW);
			} else if (under(p.el)) {
				p.el.style.setProperty('color', p.color);
				p.el.style.setProperty('text-shadow', p.shadow);
			} else continue;
			// As the frost comes in, the words change with it.
			const left = until - performance.now();
			if (left > 200) p.el.style.setProperty('transition', `color ${left}ms cubic-bezier(0.45, 0, 0.55, 1), text-shadow ${left}ms`);
			changed.push(p.el);
		}
	}

	const soon = () => {
		if (!frame) frame = requestAnimationFrame(run);
	};
	// Its own changes are to style attributes, which it doesn't watch.
	const watcher = new MutationObserver(soon);
	watcher.observe(shell, { subtree: true, childList: true, characterData: true, attributeFilter: ['class', 'hidden', 'open'] });
	addEventListener('resize', soon);
	soon();

	return () => {
		watcher.disconnect();
		removeEventListener('resize', soon);
		cancelAnimationFrame(frame);
		undo();
	};
}
