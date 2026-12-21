<script lang="ts">
  import Pause from '@lucide/svelte/icons/pause';
  import Play from '@lucide/svelte/icons/play';
  import { resolve } from '$app/paths';
  import { appearance } from '#lib/appearance.svelte.ts';
  import { pillHue } from '#lib/appearance.ts';
  import { chapterTitle } from '#lib/chapters.ts';
  import { coverHue, tintHue } from '#lib/library.ts';
  import { player } from '#lib/player.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';

  // The floating mini player (D62, mockup C7): the playing book's hue, its progress line in the pill colour,
  // and a quiet chalk play toggle. Tapping it returns to the reader without a seek.
  const chapter = $derived(
    player.doc && player.doc.chapters.length > 1 ? player.doc.chapters[player.chapter] : null,
  );
  const percent = $derived(
    player.durationMs > 0 ? Math.min(100, (player.positionMs / player.durationMs) * 100) : 0,
  );
  const cover = $derived(player.doc ? coverHue(player.doc.id) : 0);
  const hue = $derived(tintHue(cover, pillHue(appearance.effective.pill)));
  const ipad = $derived(viewport.layout === 'ipad');
</script>

{#if player.doc}
  <div class="mini" class:ipad style="--h: {hue}; --cover-h: {cover}" aria-label="Now playing">
    <a class="open" href={resolve('/read/[id]', { id: player.doc.id })}>
      <span class="cover" aria-hidden="true">{player.doc.title}</span>
      <span class="titles">
        <span class="title">{player.doc.title}</span>
        {#if chapter}<span class="chapter">{chapterTitle(chapter)}</span>{/if}
      </span>
    </a>
    <button
      class="toggle"
      aria-label={player.playing ? 'Pause' : 'Play'}
      disabled={!player.hasAudio}
      onclick={() => player.toggle()}
    >
      {#if player.playing}
        <Pause />
      {:else}
        <Play />
      {/if}
    </button>
    <span class="line" aria-hidden="true"><span style="width: {percent}%"></span></span>
  </div>
{/if}

<style>
  .mini {
    position: fixed;
    left: 0.875rem;
    right: 0.875rem;
    bottom: var(--mini-bottom, calc(1.625rem + env(safe-area-inset-bottom)));
    z-index: 12;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    height: var(--mini-height, 3.875rem);
    padding: 0 0.5625rem;
    border-radius: 1.5rem;
    background: linear-gradient(158deg, oklch(0.4 0.1 var(--h)), oklch(0.27 0.07 var(--h)));
    color: oklch(0.97 0.015 var(--h));
    box-shadow:
      inset 0 1px 0 oklch(1 0 0 / 0.16),
      var(--shadow-floating);
    overflow: hidden;
  }

  .mini.ipad {
    left: 50%;
    right: auto;
    width: min(35rem, calc(100vw - 1.75rem));
    transform: translateX(-50%);
  }

  .open {
    flex: 1;
    min-width: 0;
    min-height: var(--target);
    display: flex;
    align-items: center;
    gap: 0.75rem;
    color: inherit;
    text-decoration: none;
  }

  .cover {
    flex: none;
    width: 2.375rem;
    height: 2.875rem;
    padding: 0.3125rem;
    border-radius: 0.5rem;
    background: linear-gradient(
      158deg,
      oklch(0.52 0.135 var(--cover-h)),
      oklch(0.3 0.09 var(--cover-h))
    );
    color: oklch(0.97 0.018 var(--cover-h));
    box-shadow: inset 0 1px 0 oklch(1 0 0 / 0.2);
    font-family: var(--reading);
    font-size: 0.4375rem;
    font-weight: 700;
    line-height: 1.08;
    overflow: hidden;
  }

  .titles {
    min-width: 0;
    display: grid;
    gap: 0.0625rem;
  }

  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--reading);
    font-size: 0.9375rem;
    font-weight: 700;
    line-height: 1.2;
  }

  .chapter {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.8125rem;
    line-height: 1.3;
    opacity: 0.75;
  }

  .toggle {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    border: 0;
    border-radius: 50%;
    background: oklch(1 0 0 / 0.12);
    color: var(--chalk);
  }

  .toggle:disabled {
    opacity: 0.4;
  }

  .toggle :global(svg) {
    width: 1.3125rem;
    height: 1.3125rem;
    fill: currentColor;
    stroke: none;
  }

  .line {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 3px;
  }

  .line span {
    display: block;
    height: 100%;
    background: var(--pill);
  }
</style>
