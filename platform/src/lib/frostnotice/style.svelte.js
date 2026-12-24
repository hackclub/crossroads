// Dev mode's switches for the frost's notice on Home (FrostDev.svelte):
// wooden planks nailed around it (frostnotice/FrostCombo.svelte), on or
// off; off unless switched on.
const PLANKS = 'crossroads:frost-planks';

export const notice = $state({
	planks: typeof localStorage !== 'undefined' && localStorage.getItem(PLANKS) === '1'
});

export function setPlanks(on) {
	notice.planks = on;
	localStorage.setItem(PLANKS, on ? '1' : '0');
}
