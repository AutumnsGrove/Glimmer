<script lang="ts">
  import { resolve } from '$app/paths';
  import { chapterTitle } from '#lib/chapters.ts';
  import { player } from '#lib/player.svelte.ts';

  // The slim bar over the shelf while a document is loaded (mockups/Library.dc.html): what is playing, a
  // play/pause, and a line of where it is. Tapping it returns to the reader without a seek.
  const chapter = $derived(
    player.doc && player.doc.chapters.length > 1 ? player.doc.chapters[player.chapter] : null,
  );
  const percent = $derived(
    player.durationMs > 0 ? Math.min(100, (player.positionMs / player.durationMs) * 100) : 0,
  );
</script>

{#if player.doc}
  <div class="mini" aria-label="Now playing">
    <a class="open" href={resolve('/read/[id]', { id: player.doc.id })}>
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
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <rect x="6.5" y="5" width="4" height="14" rx="1" fill="currentColor" />
          <rect x="13.5" y="5" width="4" height="14" rx="1" fill="currentColor" />
        </svg>
      {:else}
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M8 5.5v13l11-6.5z" fill="currentColor" />
        </svg>
      {/if}
    </button>
    <span class="line" aria-hidden="true"><span style="width: {percent}%"></span></span>
  </div>
{/if}

<style>
  .mini {
    position: fixed;
    left: 0;
    right: 0;
    bottom: var(--app-nav, 0);
    z-index: 12;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--app-mini, 4.25rem);
    padding: 0.25rem max(var(--gutter), env(safe-area-inset-right))
      calc(0.25rem + var(--app-inset, env(safe-area-inset-bottom)))
      max(var(--gutter), env(safe-area-inset-left));
    background: var(--panel);
    border-top: 1px solid var(--line);
  }

  .open {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    min-height: var(--target);
    color: var(--text);
    text-decoration: none;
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
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .chapter {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.75rem;
    color: var(--text-2);
  }

  .toggle {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: var(--text);
  }

  .toggle:disabled {
    opacity: 0.4;
  }

  .toggle svg {
    width: 1.375rem;
    height: 1.375rem;
  }

  .line {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 2px;
    background: var(--line);
  }

  .line span {
    display: block;
    height: 100%;
    background: var(--pill);
  }
</style>
