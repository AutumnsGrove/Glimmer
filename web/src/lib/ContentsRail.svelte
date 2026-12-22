<script lang="ts">
  import Check from '@lucide/svelte/icons/check';
  import Library from '@lucide/svelte/icons/library';
  import { resolve } from '$app/paths';
  import BookPanel from './BookPanel.svelte';
  import Cover from './Cover.svelte';
  import ContentsList from './ContentsList.svelte';
  import MarksList from './MarksList.svelte';
  import { readFraction } from './library.ts';
  import type { Player } from './player.svelte.ts';

  // The laptop's left rail (mockups/Laptop.dc.html, AnnotateLaptop.dc.html): the way back to the library,
  // what is open, and the Contents | Marks | Book trio. It holds the same lists the phone's sheet does, so
  // there is one place the labels are written.
  let { player }: { player: Player } = $props();

  type Tab = 'contents' | 'marks' | 'book';
  let tab = $state<Tab>('contents');
  let list = $state<ContentsList>();
  let marksList = $state<MarksList>();
  let book = $state<BookPanel>();

  async function refresh() {
    if (tab === 'contents') await list?.reload();
    else if (tab === 'marks') await marksList?.reload();
    else await book?.reload();
  }

  function choose(next: Tab) {
    tab = next;
    void refresh();
  }

  // Reads how far each chapter is recorded once the list exists, and again when the tab changes. The sheet
  // reloads on every open; the rail is always open, so it does not re-ask as she reads.
  $effect(() => {
    if (list || marksList || book) void refresh();
  });

  const percent = $derived(player.doc ? Math.round(readFraction(player.doc) * 100) : 0);
</script>

<aside class="rail" aria-label="Book">
  <div class="brand">
    <span class="word">Glimmer</span>
    <a class="back" href={resolve('/')} aria-label="Back to the library">
      <Library />
    </a>
  </div>

  {#if player.doc}
    <div class="doc">
      <Cover id={player.doc.id} title={player.doc.title} size="sm" />
      <div class="who">
        <p class="name">{player.doc.title}</p>
        {#if player.doc.progress}<p class="meta">{percent}% read</p>{/if}
      </div>
    </div>
  {/if}

  <div role="tablist" aria-label="The book" class="tabs">
    <button
      role="tab"
      id="rail-tab-contents"
      aria-selected={tab === 'contents'}
      aria-controls="rail-panel-contents"
      onclick={() => choose('contents')}
    >
      Contents
    </button>
    <button
      role="tab"
      id="rail-tab-marks"
      aria-selected={tab === 'marks'}
      aria-controls="rail-panel-marks"
      onclick={() => choose('marks')}
    >
      {#if tab === 'marks'}<Check />{/if}
      Marks
    </button>
    <button
      role="tab"
      id="rail-tab-book"
      aria-selected={tab === 'book'}
      aria-controls="rail-panel-book"
      onclick={() => choose('book')}
    >
      {#if tab === 'book'}<Check />{/if}
      Book
    </button>
  </div>

  {#if player.doc}
    <div
      id="rail-panel-contents"
      role="tabpanel"
      aria-labelledby="rail-tab-contents"
      hidden={tab !== 'contents'}
      class="panel"
    >
      <ContentsList bind:this={list} {player} variant="rail" />
    </div>
    <div
      id="rail-panel-marks"
      role="tabpanel"
      aria-labelledby="rail-tab-marks"
      hidden={tab !== 'marks'}
      class="panel"
    >
      <MarksList bind:this={marksList} {player} variant="rail" />
    </div>
    <div
      id="rail-panel-book"
      role="tabpanel"
      aria-labelledby="rail-tab-book"
      hidden={tab !== 'book'}
      class="panel"
    >
      <BookPanel bind:this={book} {player} />
    </div>
  {/if}
</aside>

<style>
  .rail {
    position: sticky;
    top: 0;
    height: 100dvh;
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding: 1.25rem 0.75rem;
    background: var(--panel);
    border-right: 1px solid var(--line);
    overflow: hidden;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 0.25rem;
  }

  .word {
    flex: 1;
    font-family: var(--accent-face);
    font-size: 1.375rem;
    line-height: 1.2;
  }

  .back {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-right: -0.5rem;
    border-radius: 50%;
    color: var(--text);
  }

  .back :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .doc {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0 0.25rem;
  }

  .who {
    min-width: 0;
  }

  .name {
    margin: 0;
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }

  .meta {
    margin: 0.125rem 0 0;
    font-size: 0.75rem;
    color: var(--text-2);
  }

  .tabs {
    display: flex;
    /* Three across in the 280 px rail at the design size, folding to two rows at 200% text rather than
       clipping the Book tab against the rail's edge. */
    flex-wrap: wrap;
    gap: 0.25rem;
    padding: 0.25rem;
    background: var(--raised);
    border-radius: 1rem;
    flex: none;
  }

  .tabs button {
    flex: 1 1 auto;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.375rem;
    min-height: var(--target);
    border: 0;
    border-radius: 0.75rem;
    background: transparent;
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .tabs button[aria-selected='true'] {
    background: var(--pill);
    color: var(--pill-ink);
  }

  .tabs :global(svg) {
    width: 0.9375rem;
    height: 0.9375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .panel {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  [hidden] {
    display: none;
  }
</style>
