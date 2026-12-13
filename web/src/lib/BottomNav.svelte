<script lang="ts">
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { player } from '#lib/player.svelte.ts';

  // The phone's bottom navigation (mockups/Library.dc.html): the shelf, the document being read when one is
  // loaded, and Settings.
  const path = $derived(page.url.pathname);
</script>

<nav class="nav" aria-label="Main">
  <a href={resolve('/')} aria-current={path === '/' ? 'page' : undefined}>
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path
        d="M4 5.5h6a2 2 0 0 1 2 2v11a2 2 0 0 0-2-2H4zM20 5.5h-6a2 2 0 0 0-2 2v11a2 2 0 0 1 2-2h6z"
      />
    </svg>
    Library
  </a>
  {#if player.doc}
    <a
      href={resolve('/read/[id]', { id: player.doc.id })}
      aria-current={path.startsWith('/read/') ? 'page' : undefined}
    >
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M4 20h5" /><path d="M13.5 5.5l5 5-8 8H6v-4.5z" /><path d="M12 7l5 5" />
      </svg>
      Reading
    </a>
  {/if}
  <a href={resolve('/settings')} aria-current={path === '/settings' ? 'page' : undefined}>
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="3" />
      <path
        d="M12 3v2.5M12 18.5V21M4.2 7.5l2.2 1.3M17.6 15.2l2.2 1.3M4.2 16.5l2.2-1.3M17.6 8.8l2.2-1.3"
      />
    </svg>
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

  svg {
    width: 1.375rem;
    height: 1.375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
