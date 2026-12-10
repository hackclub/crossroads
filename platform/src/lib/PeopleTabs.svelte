<script>
	// The top of /people and /people/projects: one place looked at two ways,
	// so both names are the heading, side by side, and the one you're not on
	// is a link to it. Then a search and a sort, as the shop's.
	import { page } from '$app/state';
	import { session } from '#lib/session.svelte.js';

	let {
		q = $bindable(''),
		sort = $bindable(),
		sorts, // [{ id, label }]
		searchLabel, // the search box's name, for screen readers
		searchHint // the placeholder
	} = $props();

	const TABS = [
		{ href: '/people', label: 'People' },
		{ href: '/people/projects', label: 'Projects' }
	];
</script>

<div class="head">
	<div class="switch">
		{#each TABS as t (t.href)}
			{#if page.url.pathname === t.href}<h1>{t.label}</h1>{:else}<a href={t.href}>{t.label}</a>{/if}
		{/each}
	</div>
	{#if session.me}<a class="btn ghost" href="/people/{session.me.id}">Your profile</a>{/if}
</div>

<div class="tools">
	<label class="search">
		<span class="visually-hidden">{searchLabel}</span>
		<input type="search" bind:value={q} placeholder={searchHint} maxlength="60" />
	</label>
	<label class="sort">
		<span>Sort by</span>
		<select bind:value={sort}>
			{#each sorts as s (s.id)}<option value={s.id}>{s.label}</option>{/each}
		</select>
	</label>
</div>

<style>
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px 24px; }
	.switch { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 0.5em; font-size: clamp(48px, 5.6vw, 96px); line-height: 1.1; }
	.switch h1 { font-size: inherit; }
	.switch a { color: rgb(255 255 255 / 0.5); text-decoration: none; transition: color 0.15s; }
	.switch a:hover { color: var(--text); }

	.tools { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 24px; }
	.search { flex: 1 1 300px; max-width: 520px; }
	.search input { font-size: 24px; padding: 8px 16px; }
	/* As the shop's. */
	.sort { display: flex; align-items: center; gap: 10px; margin-left: auto; font-size: 24px; }
	.sort span { color: var(--muted); white-space: nowrap; }
	.sort select { width: auto; font-size: 22px; padding: 6px 12px; }
	.visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
	@media (max-width: 640px) {
		.sort { margin-left: 0; }
	}
</style>
