<script lang="ts">
  import type { Player } from './player.svelte.ts';

  let { player }: { player: Player } = $props();

  const SKIP_MS = 15_000;
</script>

<div class="controls">
  <button class="round" onclick={() => player.skip(-SKIP_MS)} aria-label="Back 15 seconds">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path d="M12 5a7 7 0 1 1-6.7 9" />
      <path d="M12 1.5 7.5 5 12 8.5" />
      <text x="12" y="16" text-anchor="middle">15</text>
    </svg>
  </button>
  <button
    class="play"
    onclick={() => player.toggle()}
    aria-label={player.playing ? 'Pause' : 'Play'}
  >
    {#if player.playing}
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M7 5h3.5v14H7zM13.5 5H17v14h-3.5z" />
      </svg>
    {:else}
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 5v14l11-7z" /></svg>
    {/if}
  </button>
  <button class="round" onclick={() => player.skip(SKIP_MS)} aria-label="Forward 15 seconds">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path d="M12 5a7 7 0 1 0 6.7 9" />
      <path d="M12 1.5 16.5 5 12 8.5" />
      <text x="12" y="16" text-anchor="middle">15</text>
    </svg>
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

  .round svg {
    width: 1.75rem;
    height: 1.75rem;
    fill: none;
    stroke: var(--text);
    stroke-width: 1.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .round text {
    fill: var(--text);
    stroke: none;
    font-size: 7px;
    font-weight: 600;
    font-family: var(--ui);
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

  .play svg {
    width: 2rem;
    height: 2rem;
    fill: var(--pill-ink);
  }
</style>
