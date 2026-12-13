<script lang="ts">
  import { SvelteMap } from 'svelte/reactivity';
  import { markGroups, type Mark } from '#lib/bookmarks.ts';
  import { marks } from '#lib/marks.svelte.ts';
  import { wordAtPosition } from '#lib/timeline.ts';
  import type { Player } from './player.svelte.ts';

  // One marks list for the phone's sheet and the laptop's rail: same rows, same grouping, and one component
  // so a highlight or a note is another kind of row and never a second list. Today the only kind is a
  // bookmark, so the filter offers All and Bookmarks; the rest arrive with S7.
  let {
    player,
    variant = 'sheet',
    onnavigate,
  }: { player: Player; variant?: 'sheet' | 'rail'; onnavigate?: () => void } = $props();

  let filter = $state<'all' | 'bookmark'>('all');

  /** Reads the bookmarks, then the timings of the chapters that are not the one already loaded. */
  export async function reload() {
    await marks.reload();
    if (player.doc) await marks.readClocks(player.chapter);
  }

  // The chapter on screen is the player's own timeline, which may grow while a job runs; the rest are read
  // once. Merged here rather than in the store so the clock of the current chapter stays live.
  const timings = $derived.by(() => {
    const all = new SvelteMap(marks.timings);
    if (player.words.length > 0) all.set(player.chapter, player.words);
    return all;
  });

  const groups = $derived(markGroups(marks.list, player.doc?.chapters ?? [], timings));

  const empty = $derived(marks.list.length === 0);

  /** Same path as tapping a word: open the chapter if it is another one, then seek to the marked word. */
  async function go(m: Mark) {
    onnavigate?.();
    if (m.chapter !== player.chapter) await player.openChapter(m.chapter);
    const i = wordAtPosition(player.words, m.chunk, m.word);
    if (i >= 0) player.seekWord(i);
  }
</script>

<div class="marks {variant}" aria-label="Marks">
  <div class="filters" role="group" aria-label="Show">
    <button
      aria-pressed={filter === 'all'}
      class:on={filter === 'all'}
      onclick={() => (filter = 'all')}
    >
      {#if filter === 'all'}<svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 12.5l4.5 4.5L19 7.5" />
        </svg>{/if}
      All
    </button>
    <button
      aria-pressed={filter === 'bookmark'}
      class:on={filter === 'bookmark'}
      onclick={() => (filter = 'bookmark')}
    >
      {#if filter === 'bookmark'}<svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 12.5l4.5 4.5L19 7.5" />
        </svg>{/if}
      Bookmarks
    </button>
  </div>

  {#if marks.error}
    <p class="note error" role="alert">{marks.error}</p>
  {/if}

  {#if empty}
    {#if !marks.error}
      <p class="note">Nothing marked yet. The bookmark button in the header keeps your place.</p>
    {/if}
  {:else}
    <div class="groups">
      {#each groups as group (group.chapter)}
        <section>
          <h3>{group.title}</h3>
          {#each group.marks as m (m.id)}
            <button class="row" onclick={() => go(m)}>
              <span class="glyph" aria-hidden="true">
                <svg viewBox="0 0 24 24"><path d="M7 4h10v16l-5-4-5 4z" /></svg>
              </span>
              <span class="body">
                <span class="eyebrow">
                  <span>{m.label}</span>
                  {#if m.clock}<span class="clock">{m.clock}</span>{/if}
                </span>
                <span class="excerpt">{m.excerpt}</span>
                {#if m.note}
                  <span class="note-line">{m.note}</span>
                {/if}
              </span>
            </button>
          {/each}
        </section>
      {/each}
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
    font-size: 0.8125rem;
    line-height: 1.45;
    color: var(--text-2);
  }

  .note {
    margin: 0.5rem 0 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }

  /* The rail is a narrow column: the same rows, a smaller reading face and no outer padding. */
  .rail h3 {
    padding: 0 0.25rem;
  }

  .rail .row {
    padding: 0.625rem 0.25rem;
  }

  .rail .excerpt {
    font-size: 0.9375rem;
  }
</style>
