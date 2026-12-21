<script lang="ts">
  import Check from '@lucide/svelte/icons/check';
  import X from '@lucide/svelte/icons/x';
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
        {#if tab === 'marks'}<Check />{/if}
        Marks
      </button>
      <button
        role="tab"
        id="tab-book"
        aria-selected={tab === 'book'}
        aria-controls="panel-book"
        onclick={() => choose('book')}
      >
        {#if tab === 'book'}<Check />{/if}
        Book
      </button>
    </div>
    <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
      <X />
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
    width: 100%;
    max-width: none;
    max-height: 90dvh;
    margin: 4.5rem auto 0;
    padding: 0 1.25rem calc(1.25rem + env(safe-area-inset-bottom));
    border: 0;
    border-radius: 2rem 2rem 0 0;
    background: var(--raised);
    color: var(--text);
    box-shadow:
      inset 0 1px 0 var(--edge),
      0 -30px 60px -20px oklch(0 0 0 / 0.7);
    overflow-y: auto;
  }

  dialog[open] {
    display: grid;
    gap: 0.5rem;
    align-content: start;
  }

  dialog::backdrop {
    background: oklch(0 0 0 / 0.55);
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
      width: min(35rem, calc(100% - 2rem));
      margin: auto;
      padding: 1.625rem 1.75rem 1.5rem;
      border-radius: 2rem;
    }
    .grip {
      display: none;
    }
  }

  .grip {
    width: 2.5rem;
    height: 0.25rem;
    margin: 0.625rem auto;
    border-radius: 999px;
    background: var(--text-3);
    opacity: 0.5;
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
  }

  .tabs button {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.375rem;
    min-height: var(--target);
    border: 0;
    border-radius: 999px;
    background: var(--panel);
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
  }

  .tabs button[aria-selected='true'] {
    background: var(--chalk);
    color: var(--chalk-ink);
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

  .close {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-right: -0.5rem;
    border: 0;
    background: transparent;
    color: var(--text-2);
  }

  .close :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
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
