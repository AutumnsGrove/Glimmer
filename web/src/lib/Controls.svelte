<script lang="ts">
  import Pause from '@lucide/svelte/icons/pause';
  import Play from '@lucide/svelte/icons/play';
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
  import RotateCw from '@lucide/svelte/icons/rotate-cw';
  import type { Player } from './player.svelte.ts';

  let { player }: { player: Player } = $props();

  const SKIP_MS = 15_000;
</script>

<div class="controls">
  <button class="round" onclick={() => player.skip(-SKIP_MS)} aria-label="Back 15 seconds">
    <RotateCcw /><span class="n" aria-hidden="true">15</span>
  </button>
  <button
    class="play"
    onclick={() => player.toggle()}
    aria-label={player.playing ? 'Pause' : 'Play'}
  >
    {#if player.playing}
      <Pause />
    {:else}
      <Play />
    {/if}
  </button>
  <button class="round" onclick={() => player.skip(SKIP_MS)} aria-label="Forward 15 seconds">
    <RotateCw /><span class="n" aria-hidden="true">15</span>
  </button>
</div>

<style>
  .controls {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
  }

  .round {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border: 0;
    border-radius: 50%;
    background: transparent;
  }

  .round :global(svg) {
    width: 1.75rem;
    height: 1.75rem;
    fill: none;
    stroke: var(--text);
    stroke-width: 1.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Lucide has no turn arrow with a number in it, so the 15 sits over the icon in the same grid cell. */
  .round > :global(*) {
    grid-area: 1 / 1;
  }

  .n {
    margin-top: 0.1rem;
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.5625rem;
    font-weight: 600;
    line-height: 1;
  }

  .play {
    width: 4.25rem;
    height: 4.25rem;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: 50%;
    background: var(--pill);
  }

  .play :global(svg) {
    width: 2rem;
    height: 2rem;
    fill: var(--pill-ink);
    stroke: var(--pill-ink);
  }
</style>
