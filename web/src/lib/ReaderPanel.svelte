<script lang="ts">
  import Controls from './Controls.svelte';
  import PlayState from './PlayState.svelte';
  import Seek from './Seek.svelte';
  import { RATES, type Player } from './player.svelte.ts';
  import { chapterTitle } from './chapters.ts';
  import { voiceInfo } from './voices.ts';

  // The laptop's right panel (mockups/Laptop.dc.html): where the transport, the speed, the voice and the
  // keyboard live once the reading pane has the whole centre column. Same controls as the phone's bar, laid
  // out as a column instead of a bar.
  let { player, onvoice }: { player: Player; onvoice: () => void } = $props();

  const title = $derived(
    player.doc && player.doc.chapters.length > 1
      ? chapterTitle(player.doc.chapters[player.chapter]!)
      : (player.doc?.title ?? ''),
  );
  const voice = $derived(voiceInfo(player.switchingTo ?? player.voice));

  const keys = [
    { k: 'Space', what: 'Play or pause' },
    { k: '← →', what: 'Previous or next sentence' },
    { k: '[ ]', what: 'Slower or faster' },
    { k: 'F', what: 'Focus mode' },
    { k: 'V', what: 'Choose a voice' },
    { k: 'H', what: 'Highlight the selection' },
    { k: 'N', what: 'Note the selection' },
  ];
</script>

<aside class="panel" aria-label="Playback, speed and voice">
  <section>
    <p class="eyebrow">Now reading</p>
    <p class="chapter">{title}</p>
  </section>

  <div class="playback">
    {#if player.hasAudio}<Seek {player} />{/if}
    {#if player.hasAudio}<div class="buttons"><Controls {player} /></div>{/if}
    <PlayState {player} />
  </div>

  <section>
    <p class="label" id="speed-label">Speed</p>
    <div class="rates" role="group" aria-labelledby="speed-label">
      {#each RATES as r (r)}
        <button aria-pressed={player.rate === r} onclick={() => player.setRate(r)}>{r}×</button>
      {/each}
    </div>
  </section>

  <section>
    <p class="label" id="voice-label">Voice</p>
    <!-- The visible text is the name (WCAG 2.5.3): the letter disc is aria-hidden, so an aria-label would have
         to repeat the name, detail and Change to match what is on screen. The section's label describes it. -->
    <button class="voice" onclick={onvoice} aria-describedby="voice-label">
      <span class="letter" aria-hidden="true">{voice.name.slice(0, 1)}</span>
      <span class="who">
        <span class="name">{voice.name}{player.switchingTo ? '…' : ''}</span>
        <span class="detail">{voice.detail || 'Reading voice'}</span>
      </span>
      <span class="change">Change</span>
    </button>
  </section>

  <section class="keys">
    <p class="label">Keys</p>
    <ul>
      {#each keys as key (key.k)}
        <li><kbd>{key.k}</kbd><span>{key.what}</span></li>
      {/each}
    </ul>
  </section>
</aside>

<style>
  .panel {
    position: sticky;
    top: 0;
    height: 100dvh;
    min-width: 0;
    display: grid;
    gap: 1.25rem;
    align-content: start;
    padding: 1.5rem 1.25rem;
    background: var(--panel);
    border-left: 1px solid var(--line);
    overflow-y: auto;
  }

  section {
    display: grid;
    gap: 0.5rem;
  }

  .eyebrow,
  .label {
    margin: 0;
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--text-2);
  }

  .label {
    letter-spacing: 0;
    text-transform: none;
    font-size: 0.8125rem;
  }

  .chapter {
    margin: 0;
    font-family: var(--reading);
    font-size: 1.125rem;
    font-weight: 600;
  }

  .playback {
    display: grid;
    gap: 0.5rem;
  }

  .buttons {
    display: flex;
    justify-content: center;
  }

  .rates {
    display: flex;
    /* Six across at the design size; at 200% text the row folds rather than pushing the panel past the edge,
       and each rate stays as wide as its own label so the numbers never overlap. */
    flex-wrap: wrap;
    gap: 2px;
    padding: 4px;
    border-radius: 0.75rem;
    background: var(--raised);
  }

  .rates button {
    flex: 0 0 auto;
    min-width: var(--target);
    min-height: var(--target);
    border: 0;
    border-radius: 0.5rem;
    background: transparent;
    font-size: 0.8125rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .rates button[aria-pressed='true'] {
    background: var(--pill);
    color: var(--pill-ink);
  }

  .voice {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem;
    border: 0;
    border-radius: 0.75rem;
    background: var(--raised);
    text-align: left;
  }

  .letter {
    width: 2.5rem;
    height: 2.5rem;
    display: grid;
    place-items: center;
    flex: none;
    border-radius: 50%;
    background: var(--pill);
    color: var(--pill-ink);
    font-family: var(--reading);
    font-weight: 600;
  }

  .who {
    flex: 1;
    min-width: 0;
    display: grid;
  }

  .name {
    font-size: 0.875rem;
    font-weight: 600;
  }

  .detail {
    font-size: 0.75rem;
    color: var(--text-2);
  }

  .change {
    min-height: var(--target);
    display: flex;
    align-items: center;
    padding: 0 0.875rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .keys {
    gap: 0;
    padding-top: 1rem;
    border-top: 1px solid var(--line);
  }

  ul {
    list-style: none;
    margin: 0.5rem 0 0;
    padding: 0;
    display: grid;
    gap: 0.5rem;
  }

  li {
    display: flex;
    align-items: center;
    gap: 0.625rem;
    font-size: 0.8125rem;
    color: var(--text-2);
  }

  kbd {
    min-width: 1.75rem;
    padding: 0.1875rem 0.4375rem;
    border: 1px solid var(--line);
    border-bottom-width: 2px;
    border-radius: 0.375rem;
    background: var(--panel);
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.75rem;
    font-weight: 600;
    text-align: center;
    white-space: nowrap;
  }
</style>
