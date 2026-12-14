<script lang="ts">
  import BookOpenText from '@lucide/svelte/icons/book-open-text';
  import Library from '@lucide/svelte/icons/library';
  import Settings from '@lucide/svelte/icons/settings';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { player } from '#lib/player.svelte.ts';

  // The phone's bottom navigation (mockups/Library.dc.html): the shelf, the document being read when one is
  // loaded, and Settings.
  const path = $derived(page.url.pathname);
</script>

<nav class="nav" aria-label="Main">
  <a href={resolve('/')} aria-current={path === '/' ? 'page' : undefined}>
    <Library />
    Library
  </a>
  {#if player.doc}
    <a
      href={resolve('/read/[id]', { id: player.doc.id })}
      aria-current={path.startsWith('/read/') ? 'page' : undefined}
    >
      <BookOpenText />
      Reading
    </a>
  {/if}
  <a href={resolve('/settings')} aria-current={path === '/settings' ? 'page' : undefined}>
    <Settings />
    Settings
  </a>
</nav>

<style>
  .nav {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 11;
    display: flex;
    justify-content: space-around;
    gap: 0.5rem;
    height: calc(3.5rem + env(safe-area-inset-bottom));
    padding: 0.25rem max(var(--gutter), env(safe-area-inset-right))
      calc(0.25rem + env(safe-area-inset-bottom)) max(var(--gutter), env(safe-area-inset-left));
    background: var(--panel);
    border-top: 1px solid var(--line);
  }

  a {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.125rem;
    min-height: var(--target);
    color: var(--text-2);
    font-family: var(--ui);
    font-size: 0.6875rem;
    font-weight: 600;
    text-decoration: none;
  }

  a[aria-current='page'] {
    color: var(--pill);
  }

  a :global(svg) {
    width: 1.375rem;
    height: 1.375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
