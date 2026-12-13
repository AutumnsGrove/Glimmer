<script lang="ts">
  import { SvelteMap } from 'svelte/reactivity';
  import { markGroups, type Mark } from '#lib/bookmarks.ts';
  import { bookmarks } from '#lib/bookmarks.svelte.ts';
  import { annotations } from '#lib/annotations.svelte.ts';
  import { chapterAt } from '#lib/chapters.ts';
  import { api, messageOf } from '#lib/api.ts';
  import { line } from '#lib/markstyle.ts';
  import { wordAtOffset, wordAtPosition } from '#lib/timeline.ts';
  import type { Player } from './player.svelte.ts';

  // One marks list for the phone's sheet and the laptop's rail: same rows, same grouping, and one component,
  // so a bookmark, a highlight and a note are kinds of row and never separate lists.
  let {
    player,
    variant = 'sheet',
    onnavigate,
  }: { player: Player; variant?: 'sheet' | 'rail'; onnavigate?: () => void } = $props();

  type Filter = 'all' | 'bookmark' | 'highlight' | 'note';
  const FILTERS: readonly { id: Filter; label: string }[] = [
    { id: 'all', label: 'All' },
    { id: 'bookmark', label: 'Bookmarks' },
    { id: 'highlight', label: 'Highlights' },
    { id: 'note', label: 'Notes' },
  ];

  let filter = $state<Filter>('all');
  let copying = $state(false);
  let copied = $state(false);

  /** Reads the bookmarks and the highlights, then the timings of the chapters that have a mark. */
  export async function reload() {
    await bookmarks.reload();
    await annotations.reload();
    if (player.doc) {
      const chapters = annotations.list.map((a) => chapterAt(player.doc!.chapters, a.start));
      await bookmarks.readClocks(
        player.chapter,
        chapters.filter((c) => c >= 0),
      );
    }
  }

  // The chapter on screen is the player's own timeline, which may grow while a job runs; the rest are read
  // once. Merged here rather than in a store so the clock of the current chapter stays live.
  const timings = $derived.by(() => {
    const all = new SvelteMap(bookmarks.timings);
    if (player.words.length > 0) all.set(player.chapter, player.words);
    return all;
  });

  const shownBookmarks = $derived(filter === 'all' || filter === 'bookmark' ? bookmarks.list : []);
  // Notes is a subset of Highlights: a highlight with a note is still a highlight.
  const shownAnnotations = $derived(
    filter === 'all' || filter === 'highlight'
      ? annotations.list
      : filter === 'note'
        ? annotations.list.filter((a) => a.note.trim() !== '')
        : [],
  );

  const groups = $derived(
    markGroups(shownBookmarks, shownAnnotations, player.doc?.chapters ?? [], timings),
  );
  const empty = $derived(bookmarks.list.length === 0 && annotations.list.length === 0);
  const error = $derived(bookmarks.error || annotations.error);

  /** Same path as tapping a word: open the chapter if it is another one, then seek to the marked place. */
  async function go(m: Mark) {
    onnavigate?.();
    if (m.chapter !== player.chapter) await player.openChapter(m.chapter);
    const i =
      m.kind === 'bookmark' && m.chunk !== undefined && m.word !== undefined
        ? wordAtPosition(player.words, m.chunk, m.word)
        : wordAtOffset(player.words, m.start);
    if (i >= 0) player.seekWord(i);
  }

  async function downloadMarkdown() {
    const id = player.doc?.id;
    if (!id) return;
    try {
      const md = await api.annotationsMarkdown(id);
      const url = URL.createObjectURL(new Blob([md], { type: 'text/markdown' }));
      const a = document.createElement('a');
      a.href = url;
      a.download = 'annotations.md';
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      annotations.writeError = messageOf(e);
    }
  }

  async function copyMarkdown() {
    const id = player.doc?.id;
    if (!id || copying) return;
    copying = true;
    copied = false;
    try {
      await navigator.clipboard.writeText(await api.annotationsMarkdown(id));
      copied = true;
    } catch (e) {
      annotations.writeError = messageOf(e);
    } finally {
      copying = false;
    }
  }
</script>

<div class="marks {variant}" aria-label="Marks">
  <div class="filters" role="group" aria-label="Show">
    {#each FILTERS as f (f.id)}
      <button
        aria-pressed={filter === f.id}
        class:on={filter === f.id}
        onclick={() => (filter = f.id)}
      >
        {#if filter === f.id}<svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>{/if}
        {f.label}
      </button>
    {/each}
  </div>

  {#if error}
    <p class="note error" role="alert">{error}</p>
  {/if}

  {#if empty}
    {#if !error}
      <p class="note">Nothing marked yet. A bookmark saves your place; a highlight keeps a line.</p>
    {/if}
  {:else}
    <div class="groups">
      {#each groups as group (group.chapter)}
        <section>
          <h3>{group.title}</h3>
          {#each group.marks as m (m.id)}
            <button class="row" data-kind={m.kind} onclick={() => go(m)}>
              {#if m.kind === 'bookmark'}
                <span class="glyph" aria-hidden="true">
                  <svg viewBox="0 0 24 24"><path d="M7 4h10v16l-5-4-5 4z" /></svg>
                </span>
              {:else}
                <span class="glyph" aria-hidden="true" style="--mark: {line(m.color)}">
                  <span class="bar"></span>
                </span>
              {/if}
              <span class="body">
                <span class="eyebrow">
                  <span>{m.label}</span>
                  {#if m.clock}<span class="clock">{m.clock}</span>{/if}
                </span>
                <span class="excerpt">{m.excerpt}</span>
                {#if m.note}
                  <span class="note-line" style="--mark: {line(m.color)}">
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M5 5h14v10H11l-4 4v-4H5z" />
                    </svg>
                    {m.note}
                  </span>
                {/if}
              </span>
            </button>
          {/each}
        </section>
      {/each}
    </div>
  {/if}

  {#if annotations.list.length > 0 && player.doc}
    <div class="export">
      <button onclick={() => void copyMarkdown()} disabled={copying}>
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <rect x="8" y="8" width="11" height="12" rx="2" /><path d="M5 15V6a2 2 0 0 1 2-2h8" />
        </svg>
        {copied ? 'Copied' : 'Copy Markdown'}
      </button>
      <button class="download" onclick={() => void downloadMarkdown()}>
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19h14" />
        </svg>
        Download .md
      </button>
    </div>
  {/if}
</div>

<style>
  .marks {
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  .filters {
    display: flex;
    gap: 0.375rem;
    padding: 0.375rem 0 0.5rem;
    overflow-x: auto;
    flex: none;
    scrollbar-width: none;
  }

  .filters button {
    flex: none;
    display: flex;
    align-items: center;
    gap: 0.3rem;
    min-height: var(--target);
    padding: 0 0.75rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--raised);
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .filters button.on {
    border-color: transparent;
    background: var(--pill);
    color: var(--pill-ink);
  }

  .filters svg {
    width: 1rem;
    height: 1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .groups {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  h3 {
    margin: 0.875rem 0 0.25rem;
    padding: 0 0.25rem;
    font-family: var(--ui);
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--text-2);
  }

  .row {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    width: 100%;
    min-height: 4rem;
    padding: 0.75rem 0.25rem;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    color: inherit;
    text-align: left;
  }

  .glyph {
    width: 1.375rem;
    flex: none;
    display: flex;
    justify-content: center;
    color: var(--pill);
  }

  .glyph svg {
    width: 1.375rem;
    height: 1.375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* A highlight's glyph is its color bar, not an icon: the kind is the shape, the color only says which. */
  .bar {
    width: 0.25rem;
    align-self: stretch;
    min-height: 1.5rem;
    border-radius: 0.125rem;
    background: var(--mark);
  }

  .body {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.25rem;
  }

  .eyebrow {
    display: flex;
    justify-content: space-between;
    gap: 0.75rem;
    font-family: var(--ui);
    font-size: 0.6875rem;
    font-weight: 500;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--text-2);
  }

  .clock {
    font-variant-numeric: tabular-nums;
    letter-spacing: 0;
    text-transform: none;
  }

  .excerpt {
    font-family: var(--reading);
    font-size: 1rem;
    line-height: 1.45;
    overflow-wrap: anywhere;
  }

  .note-line {
    display: flex;
    gap: 0.375rem;
    color: var(--text-2);
    font-size: 0.8125rem;
    line-height: 1.45;
  }

  .note-line svg {
    flex: none;
    width: 0.9375rem;
    height: 0.9375rem;
    margin-top: 0.1rem;
    color: var(--mark);
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .export {
    flex: none;
    display: flex;
    gap: 0.625rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--line);
  }

  .export button {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    min-height: 3rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--raised);
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 600;
    text-decoration: none;
  }

  .export .download {
    border: 0;
    background: var(--pill);
    color: var(--pill-ink);
  }

  .export svg {
    width: 1.25rem;
    height: 1.25rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .note {
    margin: 0.5rem 0 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }

  .rail h3,
  .rail .filters {
    padding: 0 0.25rem;
  }

  /* The rail is 280 px: four filters wrap rather than run off it, and two labelled export buttons stack so
     neither wraps its own name. */
  .rail .filters {
    flex-wrap: wrap;
    overflow-x: visible;
  }

  .rail .export {
    flex-direction: column;
  }

  .rail .row {
    padding: 0.625rem 0.25rem;
  }

  .rail .excerpt {
    font-size: 0.9375rem;
  }
</style>
