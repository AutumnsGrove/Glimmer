<script lang="ts">
  import { resolve } from '$app/paths';
  import Cover from './Cover.svelte';
  import ContentsList from './ContentsList.svelte';
  import { readFraction } from './library.ts';
  import type { Player } from './player.svelte.ts';

  // The laptop's left rail (mockups/Laptop.dc.html): the way back to the library, what is open, and the
  // chapters. It holds the same list the phone's sheet does, so there is one place the labels are written.
  let { player }: { player: Player } = $props();

  let list = $state<ContentsList>();

  // Reads how far each chapter is recorded once the list exists. The sheet reloads on every open; the rail
  // is always open, so it does not re-ask as she reads.
  $effect(() => {
    if (list) void list.reload();
  });

  const percent = $derived(player.doc ? Math.round(readFraction(player.doc) * 100) : 0);
</script>

<aside class="rail" aria-label="Book">
  <div class="brand">
    <span class="word">Vesper</span>
    <a class="back" href={resolve('/')} aria-label="Back to the library">
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M5 4v16M10 4v16M15 5.5l4 14.5" />
      </svg>
    </a>
  </div>

  {#if player.doc}
    <div class="doc">
      <Cover id={player.doc.id} title={player.doc.title} small />
      <div class="who">
        <p class="name">{player.doc.title}</p>
        {#if player.doc.progress}<p class="meta">{percent}% read</p>{/if}
      </div>
    </div>
  {/if}

  <p class="eyebrow">Contents</p>

  {#if player.doc}
    <ContentsList bind:this={list} {player} variant="rail" />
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

  .back svg {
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

  .eyebrow {
    margin: 0;
    padding: 0 0.75rem;
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--text-2);
  }
</style>
