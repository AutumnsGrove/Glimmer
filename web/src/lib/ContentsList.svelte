<script lang="ts">
  import { api, type ChapterNarration } from '#lib/api.ts';
  import {
    STATE_LABEL,
    chapterCost,
    chapterState,
    chapterTitle,
    hasUnnarrated,
  } from '#lib/chapters.ts';
  import { voiceInfo } from '#lib/voices.ts';
  import type { Player } from './player.svelte.ts';

  // One contents list for the phone's sheet and the laptop's rail: same chapters, same wording for how far
  // each one is recorded, and one fetch of GET /documents/{id}/narration. The two shapes differ only in CSS.
  let {
    player,
    variant = 'sheet',
    onnavigate,
  }: { player: Player; variant?: 'sheet' | 'rail'; onnavigate?: () => void } = $props();

  let narration = $state<ChapterNarration[]>([]);
  let failed = $state(false);
  let nav = $state<HTMLElement | null>(null);

  /** The recorded state is read when the list appears, not kept: it changes while a job runs. */
  export async function reload() {
    failed = false;
    try {
      narration = (await api.getNarration(player.doc!.id)).chapters;
    } catch {
      failed = true;
    }
  }

  const chapters = $derived(player.doc?.chapters ?? []);
  const voiceName = $derived(voiceInfo(player.voice).name);

  function go(idx: number) {
    onnavigate?.();
    void player.openChapter(idx);
  }

  function rest() {
    onnavigate?.();
    void player.narrateRest();
  }

  // A long book's rail only shows a window of chapters, so the one being read is brought into the middle of
  // it. Scrolled on the rail itself, never the window: the reading pane decides where the page is.
  $effect(() => {
    if (variant !== 'rail' || !nav) return;
    void player.chapter;
    void chapters.length;
    const row = nav.querySelector<HTMLElement>('[aria-current="true"]');
    if (row) nav.scrollTo({ top: row.offsetTop - nav.clientHeight / 2 + row.clientHeight / 2 });
  });
</script>

<nav bind:this={nav} class="contents {variant}" aria-label="Chapters">
  <ol>
    {#each chapters as c (c.idx)}
      {@const state = chapterState(c.idx, player.chapter, narration[c.idx])}
      <li>
        <button
          onclick={() => go(c.idx)}
          aria-current={c.idx === player.chapter ? 'true' : undefined}
        >
          <span class="num">{c.idx + 1}</span>
          <span class="title">{chapterTitle(c)}</span>
          <span class="state" data-state={state}>
            {STATE_LABEL[state]}
            {#if chapterCost(narration[c.idx])}
              <span class="cost">{chapterCost(narration[c.idx])}</span>
            {/if}
          </span>
        </button>
      </li>
    {/each}
  </ol>

  {#if failed}
    <p class="note" role="alert">
      How far each chapter is recorded could not be read. The chapters still open.
    </p>
  {:else if hasUnnarrated(narration)}
    <button class="rest" onclick={rest}>Narrate the rest in {voiceName}</button>
  {/if}
</nav>

<style>
  nav {
    position: relative;
  }

  ol {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  li + li {
    border-top: 1px solid var(--line);
  }

  li button {
    display: grid;
    grid-template-columns: 1.75rem 1fr auto;
    grid-template-areas: 'num title state';
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    min-height: 3.25rem;
    padding: 0.5rem 0;
    border: 0;
    background: transparent;
    text-align: left;
  }

  .num {
    grid-area: num;
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
  }

  .title {
    grid-area: title;
    font-weight: 500;
    overflow-wrap: anywhere;
  }

  li button[aria-current='true'] .title {
    font-weight: 700;
  }

  .state {
    grid-area: state;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 0.125rem;
    font-size: 0.8125rem;
    color: var(--text-2);
  }

  /* What the provider charged for this chapter, under what it is. It is a fact about the chapter, not a
     control, so it sits in the same cell and takes no tap. */
  .cost {
    font-size: 0.75rem;
  }

  .state[data-state='reading'] {
    color: var(--pill);
    font-weight: 600;
  }

  .note {
    margin: 0.5rem 0 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .rest {
    width: 100%;
    min-height: 3.25rem;
    margin-top: 0.5rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: transparent;
    font-weight: 600;
  }

  /* The rail: the chapter being read is a raised row, and its state sits under the title. Rows are padded
     out to the rail's edges, so the highlight reaches them. */
  .rail {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  .rail ol {
    display: grid;
    gap: 2px;
  }

  .rail li + li {
    border-top: 0;
  }

  .rail li button {
    grid-template-columns: 1.25rem 1fr;
    grid-template-areas:
      'num title'
      '. state';
    gap: 0.125rem 0.75rem;
    padding: 0.375rem 0.75rem;
    border-radius: 0.625rem;
  }

  .rail li button[aria-current='true'] {
    background: var(--raised);
  }

  .rail .state {
    font-size: 0.75rem;
  }

  .rail .rest {
    margin-top: 0.75rem;
  }
</style>
