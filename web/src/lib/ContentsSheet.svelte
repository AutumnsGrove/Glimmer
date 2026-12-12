<script lang="ts">
  import ContentsList from './ContentsList.svelte';
  import type { Player } from './player.svelte.ts';

  let { player, dialog = $bindable() }: { player: Player; dialog?: HTMLDialogElement } = $props();

  let list = $state<ContentsList>();

  /** Opens the sheet and reads how far each chapter is recorded, which changes while a job runs. */
  export async function open() {
    dialog?.showModal();
    await list?.reload();
  }
</script>

<dialog bind:this={dialog} aria-labelledby="contents-title">
  <div class="grip" aria-hidden="true"></div>
  <header>
    <h2 id="contents-title">Chapters</h2>
    <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>

  <ContentsList bind:this={list} {player} onnavigate={() => dialog?.close()} />
</dialog>

<style>
  dialog {
    width: min(100%, 32rem);
    max-width: none;
    max-height: 90dvh;
    margin: auto auto 0;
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
    justify-content: space-between;
  }

  h2 {
    font-family: var(--ui);
    font-size: 1.25rem;
    font-weight: 600;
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
</style>
