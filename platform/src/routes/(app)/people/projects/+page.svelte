<script>
	// Everyone's projects in a grid (GET /api/people/projects), the most
	// approved hours first or sorted another way, and a search by name. Each
	// opens its owner's profile at that project. Anyone signed in can see it.
	import { get, peek } from '#lib/api.js';
	import { session } from '#lib/session.svelte.js';
	import { hours, PROJECT_CATEGORIES } from '#lib/format.js';
	import PeopleTabs from '#lib/PeopleTabs.svelte';

	// The ways the grid can be sorted (api/people.go's projectSorts).
	const SORTS = [
		{ id: 'hours', label: 'Approved hours' },
		{ id: 'stamps', label: 'Stamps' },
		{ id: 'newest', label: 'Newest' },
		{ id: 'shipped', label: 'Recently shipped' }
	];
	// The postmark, as on the project's own postcard (lib/ProjectPostcard.svelte).
	const STATUSES = {
		approved: { label: 'Approved', tone: 'good' },
		in_review: { label: 'In review', tone: 'info' },
		building: { label: 'Building', tone: '' }
	};
	const STAMPS_SHOWN = 3; // the newest few; the count says how many in all
	const plural = (n, word) => `${n} ${word}${n === 1 ? '' : 's'}`;

	let q = $state('');
	let sort = $state('hours');
	let projects = $state(peek('/people/projects') ?? null);
	let error = $state('');
	let failedShots = $state({});
	let failedPictures = $state({});

	// Searched as they type, a moment after they stop. Only the latest
	// search's answer counts, whichever comes back last.
	let timer;
	let latest = '';
	$effect(() => {
		const query = new URLSearchParams();
		if (q.trim()) query.set('q', q.trim());
		if (sort !== 'hours') query.set('sort', sort);
		const path = query.size ? `/people/projects?${query}` : '/people/projects';
		latest = path;
		clearTimeout(timer);
		timer = setTimeout(
			() => {
				get(path)
					.then((found) => {
						if (path !== latest) return;
						projects = found;
						error = '';
					})
					.catch((e) => {
						if (path === latest) error = e.message;
					});
			},
			q ? 250 : 0
		);
		return () => clearTimeout(timer);
	});
</script>

<svelte:head><title>Projects on Crossroads</title></svelte:head>

{#if !session.me}
	<div class="postcard loading" role="status"><span class="visually-hidden">Loading…</span></div>
{:else}
<div class="stack-lg">
	<div class="stack">
		<PeopleTabs bind:q bind:sort sorts={SORTS} searchLabel="Find a project by name" searchHint="Find a project" />
	</div>

	{#if error}<p class="callout warn">{error}</p>{/if}

	{#if projects === null}
		<div class="postcards">
			{#each [0, 1, 2] as i (i)}<div class="postcard loading" role="status"><span class="visually-hidden">Loading…</span></div>{/each}
		</div>
	{:else if !projects.length}
		<p class="muted">{q.trim() ? `No project called “${q.trim()}” yet.` : 'Nobody has a project yet.'}</p>
	{:else}
		<ul class="postcards" role="list">
			{#each projects as p (p.id)}
				{@const status = STATUSES[p.status] ?? STATUSES.building}
				<li>
					<a class="postcard" href="/people/{p.owner.id}?project={p.id}">
						<span class="shot">
							{#if p.screenshot_url && !failedShots[p.id]}
								<img src={p.screenshot_url} alt="" loading="lazy" onerror={() => (failedShots[p.id] = true)} />
							{:else}
								<span class="no-shot">No screenshot yet</span>
							{/if}
						</span>
						<!-- The special stamps stuck on it, tilted as they're stuck. -->
						{#if p.stamps.length}
							<span class="stuck" aria-hidden="true">
								{#each p.stamps.slice(-STAMPS_SHOWN) as st (st.id)}
									{#if st.type.image_url}<img src={st.type.image_url} alt="" style="rotate: {st.rotation}deg" />{/if}
								{/each}
							</span>
						{/if}
						<span class="writing">
							<span class="top">
								<span class="name">{p.name}</span>
								<span class="postmark {status.tone}">Crossroads<br />{status.label}</span>
							</span>
							<span class="message">{p.description || 'No description yet.'}</span>
							<span class="facts">
								{[
									`${hours(p.approved_seconds)} approved`,
									plural(p.ships, 'ship'),
									p.stamps.length ? plural(p.stamps.length, 'stamp') : null,
									p.hardware ? 'Hardware' : PROJECT_CATEGORIES[p.category]
								].filter(Boolean).join(' · ')}
							</span>
							<span class="owner">
								{#if p.owner.slack_id && !failedPictures[p.owner.id]}
									<img class="picture" src="https://cachet.dunkirk.sh/users/{p.owner.slack_id}/r" alt="" loading="lazy" onerror={() => (failedPictures[p.owner.id] = true)} />
								{:else}
									<span class="picture initial" aria-hidden="true">{p.owner.name.slice(0, 1)}</span>
								{/if}
								<span>{p.owner.name}</span>
							</span>
						</span>
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</div>
{/if}

<style>
	.postcards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr)); gap: 32px; margin: 0; padding: 0; list-style: none; }
	.postcards li { display: flex; min-width: 0; }
	/* Cream card stock, as the project's own postcard: the screenshot printed
	   on it with a white border, written on below, the status postmarked. */
	.postcard {
		--ink: #2b2522;
		--ink-soft: #5c524c;
		--rule: rgb(43 37 34 / 0.32);
		position: relative;
		display: flex;
		flex-direction: column;
		gap: 18px;
		width: 100%;
		padding: 16px 16px 18px;
		color: var(--ink);
		text-decoration: none;
		text-shadow: none;
		background: linear-gradient(rgb(239 233 220 / 0.94), rgb(239 233 220 / 0.94)), var(--leak);
		border-radius: 6px;
		box-shadow: 0 2px 4px rgb(0 0 0 / 0.3), 0 14px 30px rgb(0 0 0 / 0.45);
	}
	.postcard:hover .name { text-decoration: underline; text-underline-offset: 5px; text-decoration-thickness: 2px; }
	.postcard:focus-visible { outline: 3px solid var(--text); outline-offset: 4px; }
	.shot { display: block; aspect-ratio: 16 / 10; overflow: hidden; border: 8px solid #fbf8f1; background: var(--navy-deep); box-shadow: 0 1px 3px rgb(0 0 0 / 0.25); }
	.shot img { display: block; width: 100%; height: 100%; object-fit: cover; }
	.no-shot { display: grid; place-items: center; height: 100%; font-size: 22px; color: rgb(255 255 255 / 0.8); }
	.stuck { position: absolute; top: 4px; right: 6px; display: flex; align-items: center; }
	.stuck img { height: 64px; width: auto; max-width: 86px; margin-left: -18px; filter: drop-shadow(0 3px 5px rgb(0 0 0 / 0.55)); }
	.writing { position: relative; display: flex; flex-direction: column; gap: 10px; flex: 1; min-width: 0; padding: 0 6px; }
	.top { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
	.name { padding-top: 6px; font-size: 34px; line-height: 1.05; overflow-wrap: anywhere; }
	.postmark {
		--mark: #2f4566;
		flex: none;
		margin: -4px -2px -10px 0;
		display: grid;
		place-content: center;
		width: 74px;
		height: 74px;
		font-size: 11px;
		line-height: 1.25;
		letter-spacing: 0.08em;
		text-align: center;
		text-transform: uppercase;
		color: var(--mark);
		border: 2px solid var(--mark);
		border-radius: 50%;
		rotate: -14deg;
		opacity: 0.85;
	}
	.postmark.good { --mark: #3d6b2c; }
	.postmark:not(.good, .info) { --mark: #6b5f57; }
	.message {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		font-size: 22px;
		line-height: 1.3;
		color: var(--ink-soft);
		overflow-wrap: anywhere;
	}
	.facts { margin-top: auto; padding-top: 10px; font-size: 21px; font-variant-numeric: tabular-nums; border-top: 1px solid var(--rule); }
	.owner { display: flex; align-items: center; gap: 10px; font-size: 22px; color: var(--ink-soft); }
	.picture { flex: none; width: 32px; height: 32px; border-radius: 50%; object-fit: cover; }
	.picture.initial { display: grid; place-items: center; font-size: 18px; background: var(--navy-deep); color: var(--text); }
	.loading { min-height: 420px; opacity: 0.45; }
	.visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

	/* Under the frost: a paper darker than the frost anywhere, so it
	   comes out an even slate blue instead of flipping to brown where the frost
	   is darker (the frost takes each colour from its own), and light enough
	   that the frost's crystals stay quiet behind the words. */
	:global(.frosted) .postcard { --ink-soft: #423a35; background: linear-gradient(rgb(160 160 152 / 0.94), rgb(160 160 152 / 0.94)), var(--leak); }
</style>
