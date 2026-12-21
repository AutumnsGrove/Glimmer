<script lang="ts">
  import FileText from '@lucide/svelte/icons/file-text';
  import { coverHue, isPlainCover } from './library.ts';

  // The cover is the book's identity: its title in Atkinson on a lit gradient of its own hue, with the author at
  // the foot (D62). A text added here has a neutral Lift cover with a text glyph instead.
  let {
    id,
    title,
    author = '',
    origin = '',
    source = '',
    size = 'md',
  }: {
    id: string;
    title: string;
    author?: string;
    origin?: string;
    source?: string;
    size?: 'md' | 'lead' | 'wide' | 'fill' | 'xl' | 'sm' | 'line';
  } = $props();

  const plain = $derived(isPlainCover({ origin, author, source }));
</script>

<span class="cover {size}" class:plain style="--h: {coverHue(id)}" aria-hidden="true">
  <b>{title}</b>
  {#if plain}
    <FileText />
  {:else if author.trim() && size !== 'sm' && size !== 'line'}
    <i>{author.trim()}</i>
  {/if}
</span>

<style>
  .cover {
    position: relative;
    flex: none;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    overflow: hidden;
    width: 6.5rem;
    height: 8.75rem;
    padding: 0.75rem 0.6875rem 0.6875rem;
    border-radius: 0.75rem;
    background: linear-gradient(158deg, oklch(0.52 0.135 var(--h)), oklch(0.3 0.09 var(--h)));
    color: oklch(0.97 0.018 var(--h));
    box-shadow:
      inset 0 1px 0 oklch(1 0 0 / 0.2),
      var(--shadow-cover);
  }

  .cover.plain {
    background: linear-gradient(158deg, var(--lift), var(--raised));
    color: var(--text);
  }

  b {
    font-family: var(--reading);
    font-size: 1.0625rem;
    font-weight: 700;
    line-height: 1.08;
    text-wrap: balance;
    overflow: hidden;
  }

  i {
    font-family: var(--ui);
    font-size: 0.5625rem;
    font-style: normal;
    font-weight: 500;
    line-height: 1.2;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    opacity: 0.78;
    overflow: hidden;
  }

  .cover :global(svg) {
    width: 0.875rem;
    height: 0.875rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
    opacity: 0.7;
  }

  .lead {
    width: 6.25rem;
    height: 8.875rem;
    padding: 0.75rem 0.6875rem 0.6875rem;
  }

  .lead b {
    font-size: 0.9375rem;
  }

  .wide {
    width: 4.75rem;
    height: 6.75rem;
    padding: 0.5625rem;
  }

  .wide b {
    font-size: 0.75rem;
  }

  .wide i {
    font-size: 0.5rem;
  }

  .fill {
    width: 100%;
    height: auto;
    aspect-ratio: 3 / 4;
    padding: 1rem 0.875rem 0.875rem;
    border-radius: 0.875rem;
  }

  .fill b {
    font-size: 1.3125rem;
  }

  .fill i {
    font-size: 0.65625rem;
  }

  .xl {
    width: 7.25rem;
    height: 10.25rem;
    padding: 0.75rem 0.6875rem 0.6875rem;
  }

  .xl b {
    font-size: 1.125rem;
  }

  .sm {
    width: 3.25rem;
    height: 4.625rem;
    padding: 0.4375rem;
    border-radius: 0.625rem;
  }

  .sm b {
    font-size: 0.59375rem;
  }

  .sm :global(svg) {
    width: 0.75rem;
    height: 0.75rem;
  }

  .line {
    width: 2.5rem;
    height: 3.5rem;
    padding: 0.3125rem;
    border-radius: 0.4375rem;
    box-shadow: inset 0 1px 0 oklch(1 0 0 / 0.2);
  }

  .line b {
    font-size: 0.4375rem;
  }

  .line :global(svg) {
    width: 0.625rem;
    height: 0.625rem;
  }

  @media (min-width: 768px) {
    .fill b {
      font-size: 1.0625rem;
    }

    .fill i {
      font-size: 0.5625rem;
    }
  }

  @media (min-width: 1280px) {
    .fill b {
      font-size: 1rem;
    }
  }
</style>
