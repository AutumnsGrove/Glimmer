<script lang="ts">
  import BookOpenText from '@lucide/svelte/icons/book-open-text';
  import Library from '@lucide/svelte/icons/library';
  import Settings from '@lucide/svelte/icons/settings';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { lastDocument } from '#lib/lastdoc.svelte.ts';
  import { READING_EMPTY_QUERY, readingTarget } from '#lib/navigation.ts';
  import { player } from '#lib/player.svelte.ts';

  // The phone's floating island (D62, mockup C7): Library, Reading and Settings. Reading is always present
  // and opens the document last opened; with nothing open yet it asks the library to say so.
  const path = $derived(page.url.pathname);
  const target = $derived(readingTarget(lastDocument.id || player.doc?.id || ''));
</script>

<nav class="nav" aria-label="Main">
  <a href={resolve('/')} aria-current={path === '/' ? 'page' : undefined}>
    <Library />
    Library
  </a>
  <!-- Both branches call resolve(); the rule only reads a bare call as the whole attribute. -->
  <!-- eslint-disable svelte/no-navigation-without-resolve -->
  <a
    href={target.kind === 'document'
      ? resolve('/read/[id]', { id: target.id })
      : `${resolve('/')}?${READING_EMPTY_QUERY}`}
    aria-current={path.startsWith('/read/') ? 'page' : undefined}
  >
    <BookOpenText />
    Reading
  </a>
  <!-- eslint-enable svelte/no-navigation-without-resolve -->
  <a href={resolve('/settings')} aria-current={path === '/settings' ? 'page' : undefined}>
    <Settings />
    Settings
  </a>
</nav>

<style>
  .nav {
    position: fixed;
    left: 0.875rem;
    right: 0.875rem;
    bottom: calc(1.375rem + env(safe-area-inset-bottom));
    z-index: 11;
    display: flex;
    gap: 0.25rem;
    height: 4rem;
    padding: 0.375rem;
    border-radius: 2rem;
    background: var(--raised);
    box-shadow:
      inset 0 1px 0 var(--edge),
      var(--shadow-floating);
  }

  a {
    flex: 1;
    min-width: 0;
    min-height: var(--target);
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 2px;
    border-radius: 1.625rem;
    color: var(--text-3);
    font-family: var(--ui);
    font-size: 0.71875rem;
    font-weight: 500;
    line-height: 1.3;
    text-decoration: none;
  }

  a[aria-current='page'] {
    background: var(--lift);
    color: var(--text);
    box-shadow: inset 0 1px 0 var(--edge);
  }

  a :global(svg) {
    width: 1.3125rem;
    height: 1.3125rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
