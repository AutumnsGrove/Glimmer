<script lang="ts">
  import type { Player } from './player.svelte.ts';

  let { player }: { player: Player } = $props();

  /** Minutes and seconds, with hours only when there are any. */
  function clock(ms: number): string {
    const total = Math.max(0, Math.floor(ms / 1000));
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = String(total % 60).padStart(2, '0');
    return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`;
  }
</script>

<div class="seek">
  <input
    type="range"
    aria-label="Position in the recording"
    min="0"
    max={Math.max(player.durationMs, 1)}
    step="100"
    value={Math.min(player.positionMs, player.durationMs)}
    oninput={(e) => player.seekMs(Number(e.currentTarget.value))}
  />
  <div class="times">
    <span>{clock(player.positionMs)}</span>
    <span>{clock(player.durationMs)}</span>
  </div>
</div>

<style>
  .seek {
    display: grid;
    width: 100%;
  }

  /* A 16px thumb inside a 44px hit row (mockups/README.md) */
  input[type='range'] {
    -webkit-appearance: none;
    appearance: none;
    width: 100%;
    height: var(--target);
    margin: 0;
    background: transparent;
    cursor: pointer;
  }

  input[type='range']::-webkit-slider-runnable-track {
    height: 4px;
    border-radius: 2px;
    background: var(--line);
  }

  input[type='range']::-moz-range-track {
    height: 4px;
    border-radius: 2px;
    background: var(--line);
  }

  input[type='range']::-webkit-slider-thumb {
    -webkit-appearance: none;
    width: 16px;
    height: 16px;
    margin-top: -6px;
    border-radius: 50%;
    border: 0;
    background: var(--pill);
  }

  input[type='range']::-moz-range-thumb {
    width: 16px;
    height: 16px;
    border-radius: 50%;
    border: 0;
    background: var(--pill);
  }

  .times {
    display: flex;
    justify-content: space-between;
    margin-top: -0.5rem;
    font-size: 0.8125rem;
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
  }
</style>
