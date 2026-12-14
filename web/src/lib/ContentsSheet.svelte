<script lang="ts">
  import BookPanel from './BookPanel.svelte';
  import ContentsList from './ContentsList.svelte';
  import MarksList from './MarksList.svelte';
  import type { Player } from './player.svelte.ts';

  // The phone's contents sheet. Its other tabs are Marks (mockups/Marks.dc.html) and Book (mockups/Book.dc.html),
  // the same trio the laptop's rail carries, so there is one list of chapters, one list of marks and one pair of
  // book actions behind both.
  let { player, dialog = $bindable() }: { player: Player; dialog?: HTMLDialogElement } = $props();

  let list = $state<ContentsList>();
  let marksList = $state<MarksList>();
  let book = $state<BookPanel>();
  let tab = $state<Tab>('contents');

  type Tab = 'contents' | 'marks' | 'book';

  /** Opens the sheet and reads the tab it opens on, which changes while jobs run. */
  export async function open(which: Tab = 'contents') {
    tab = which;
    dialog?.showModal();
    await refresh();
  }

  async function refresh() {
    if (tab === 'contents') await list?.reload();
    else if (tab === 'marks') await marksList?.reload();
    else await book?.reload();
  }

  function choose(next: Tab) {
    tab = next;
    void refresh();
  }
</script>

<dialog bind:this={dialog} aria-label="Contents and marks">
  <div class="grip" aria-hidden="true"></div>
  <header>
    <div role="tablist" aria-label="The book" class="tabs">
      <button
        role="tab"
        id="tab-contents"
        aria-selected={tab === 'contents'}
        aria-controls="panel-contents"
        onclick={() => choose('contents')}
      >
        Contents
      </button>
      <button
        role="tab"
        id="tab-marks"
        aria-selected={tab === 'marks'}
        aria-controls="panel-marks"
        onclick={() => choose('marks')}
      >
        {#if tab === 'marks'}<svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>{/if}
        Marks
      </button>
      <button
        role="tab"
        id="tab-book"
        aria-selected={tab === 'book'}
        aria-controls="panel-book"
        onclick={() => choose('book')}
      >
        {#if tab === 'book'}<svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>{/if}
        Book
      </button>
    </div>
    <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>

  <div
    id="panel-contents"
    role="tabpanel"
    aria-labelledby="tab-contents"
    hidden={tab !== 'contents'}
  >
    <ContentsList bind:this={list} {player} onnavigate={() => dialog?.close()} />
  </div>
  <div id="panel-marks" role="tabpanel" aria-labelledby="tab-marks" hidden={tab !== 'marks'}>
    <MarksList bind:this={marksList} {player} onnavigate={() => dialog?.close()} />
  </div>
  <div id="panel-book" role="tabpanel" aria-labelledby="tab-book" hidden={tab !== 'book'}>
    <BookPanel bind:this={book} {player} onnavigate={() => dialog?.close()} />
  </div>
</dialog>

<style>
  dialog {
    width: min(100%, 32rem);
    max-width: none;
    max-height: 90dvh;
    margin: 4.5rem auto 0;
    padding: 0.5rem var(--gutter) 1.5rem;
    border: 0;
    border-radius: 1.75rem 1.75rem 0 0;
    background: var(--panel);
    color: var(--text);
    overflow-y: auto;
  }

  dialog[open] {
    display: grid;
    gap: 0.5rem;
    align-content: start;
  }

  dialog::backdrop {
    background: oklch(0.1 0.03 295 / 0.6);
  }

  @media (max-width: 39.999rem) {
    /* On a phone the sheet is the whole pane below the header, as the board draws it, so the transport does
       not show through underneath it. */
    dialog {
      height: calc(100dvh - 4.5rem);
      max-height: none;
    }
  }

  @media (min-width: 40rem) {
    dialog {
      margin: auto;
      border-radius: 1.75rem;
      padding-top: 1.5rem;
    }
    .grip {
      display: none;
    }
  }

  .grip {
    width: 2.25rem;
    height: 0.25rem;
    margin: 0 auto;
    border-radius: 999px;
    background: var(--line);
  }

  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .tabs {
    flex: 1;
    display: flex;
    gap: 0.25rem;
    padding: 0.25rem;
    background: var(--raised);
    border-radius: 1rem;
  }

  .tabs button {
    flex: 1;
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

  .tabs svg {
    width: 0.9375rem;
    height: 0.9375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .close {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-right: -0.5rem;
    border: 0;
    background: transparent;
  }

  .close svg {
    width: 1.375rem;
    height: 1.375rem;
    fill: none;
    stroke: var(--text);
    stroke-width: 2;
    stroke-linecap: round;
  }

  [role='tabpanel'] {
    min-height: 0;
  }

  [hidden] {
    display: none;
  }
</style>
