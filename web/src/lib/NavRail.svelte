<script lang="ts">
  import BookOpenText from '@lucide/svelte/icons/book-open-text';
  import Library from '@lucide/svelte/icons/library';
  import Settings from '@lucide/svelte/icons/settings';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { lastDocument } from '#lib/lastdoc.svelte.ts';
  import { READING_EMPTY_QUERY, readingTarget } from '#lib/navigation.ts';
  import { player } from '#lib/player.svelte.ts';

  // The laptop's icon rail (D62, mockup C3): the wordmark's G, then Library, Reading and Settings. The reader
  // draws its own rails, so this one belongs to the chrome screens only.
  const path = $derived(page.url.pathname);
  const target = $derived(readingTarget(lastDocument.id || player.doc?.id || ''));
</script>

<nav class="rail" aria-label="Main">
  <span class="brand" aria-hidden="true">G</span>
  <a href={resolve('/')} aria-label="Library" aria-current={path === '/' ? 'page' : undefined}>
    <Library />
  </a>
  <!-- Both branches call resolve(); the rule only reads a bare call as the whole attribute. -->
  <!-- eslint-disable svelte/no-navigation-without-resolve -->
  <a
    href={target.kind === 'document'
      ? resolve('/read/[id]', { id: target.id })
      : `${resolve('/')}?${READING_EMPTY_QUERY}`}
    aria-label="Reading"
    aria-current={path.startsWith('/read/') ? 'page' : undefined}
  >
    <BookOpenText />
  </a>
  <!-- eslint-enable svelte/no-navigation-without-resolve -->
  <span class="spacer" aria-hidden="true"></span>
  <a
    href={resolve('/settings')}
    aria-label="Settings"
    aria-current={path === '/settings' ? 'page' : undefined}
  >
    <Settings />
  </a>
</nav>

<style>
  .rail {
    position: fixed;
    left: 0;
    top: 0;
    bottom: 0;
    z-index: 10;
    width: 5.25rem;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.5rem;
    padding: 1.625rem 0 calc(1.375rem + env(safe-area-inset-bottom));
    box-shadow: inset -1px 0 0 var(--line);
  }

  .brand {
    margin-bottom: 1.125rem;
    font-family: var(--accent-face);
    font-size: 2rem;
    line-height: 1;
    color: var(--text);
  }

  .spacer {
    flex: 1;
  }

  a {
    width: 3.25rem;
    height: 3.25rem;
    display: grid;
    place-items: center;
    border-radius: 1rem;
    color: var(--text-3);
  }

  a[aria-current='page'] {
    background: var(--panel);
    color: var(--text);
    box-shadow: inset 0 1px 0 var(--edge);
  }

  a :global(svg) {
    width: 1.375rem;
    height: 1.375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
