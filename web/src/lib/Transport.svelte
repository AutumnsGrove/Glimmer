<script lang="ts">
  import Seek from './Seek.svelte';
  import Controls from './Controls.svelte';
  import PlayState from './PlayState.svelte';
  import { RATES, type Player } from './player.svelte.ts';

  import { voiceInfo } from './voices.ts';

  let { player, onvoice }: { player: Player; onvoice: () => void } = $props();

  function nextRate() {
    const i = RATES.findIndex((r) => r === player.rate);
    player.setRate(RATES[(i + 1) % RATES.length]!);
  }

  const voiceName = $derived(voiceInfo(player.switchingTo ?? player.voice).name);
  const rateLabel = $derived(`${player.rate}×`);
</script>

{#snippet voiceChip()}
  <button class="chip voice" onclick={onvoice} aria-label={`Voice, ${voiceName}. Press to change.`}>
    {voiceName}{player.switchingTo ? '…' : ''}
  </button>
{/snippet}

<section class="transport" aria-label="Playback">
  {#if player.hasAudio}
    <div class="seek"><Seek {player} /></div>
    <div class="row">
      <button
        class="chip rate"
        onclick={nextRate}
        aria-label={`Speed, ${rateLabel}. Press to change.`}
      >
        {rateLabel}
      </button>

      <div class="controls"><Controls {player} /></div>

      <div class="voice">{@render voiceChip()}</div>
    </div>
  {:else}
    <div class="row"><div class="voice">{@render voiceChip()}</div></div>
  {/if}

  <div class="state"><PlayState {player} /></div>
</section>

<style>
  /* Two shapes from one set of children. On a phone the seek bar is a row of its own and the controls sit in
     the thumb zone; from the iPad up the whole bar floats over the text as one line, in the board's order
     (back, play, forward, seek, speed, voice). The children are placed by area, so neither shape is a copy. */
  .transport {
    position: fixed;
    inset: auto 0 0 0;
    /* The horizontal padding is px, not the rem gutter, so a 200% text size does not eat the width the
       controls need. */
    padding: 1rem 16px calc(1rem + env(safe-area-inset-bottom));
    background: var(--panel);
    border-radius: 1.5rem 1.5rem 0 0;
    border-top: 1px solid var(--line);
    /* A column on the phone, so a 200% text size makes the row of controls wrap instead of overflow. */
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    max-width: 44rem;
    margin: 0 auto;
  }

  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem 0.75rem;
  }

  .seek {
    grid-area: seek;
    min-width: 0;
  }

  .rate {
    grid-area: rate;
    justify-self: start;
  }

  .controls {
    grid-area: controls;
  }

  .voice {
    grid-area: voice;
    justify-self: end;
  }

  .state {
    grid-column: 1 / -1;
  }

  .chip {
    min-width: var(--target);
    min-height: var(--target);
    padding: 0 1rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--raised);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }

  .chip.voice {
    max-width: 7.5rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* 768 px, the iPad's first width (src/lib/viewport.ts): from here the bar floats in one line. */
  @media (min-width: 768px) {
    .transport {
      /* The row's children become the grid items, and the board's one-line shape returns. */
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) auto auto;
      grid-template-areas: 'controls seek rate voice';
      align-items: center;
      gap: 0.75rem;
      /* Floating, so the text scrolls under it and the last line can clear it (mockups/iPad.dc.html) */
      inset: auto auto calc(1.5rem + env(safe-area-inset-bottom)) 50%;
      transform: translateX(-50%);
      /* As wide as the reading column plus its bar padding, so it sits over the text it belongs to */
      width: min(44rem, calc(var(--measure, 40rem) + 2rem), calc(100% - 2 * var(--gutter)));
      padding: 0.625rem 1rem;
      border: 1px solid var(--line);
      border-radius: 2.25rem;
      box-shadow: 0 12px 32px oklch(0.1 0.03 295 / 0.45);
    }

    .row {
      display: contents;
    }
  }
</style>
