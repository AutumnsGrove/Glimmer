<script lang="ts">
  // Latin subsets only: the app's text is English, and each subset is one woff2 the CSP can serve itself.
  import '@fontsource/atkinson-hyperlegible/latin-400.css';
  import '@fontsource/atkinson-hyperlegible/latin-700.css';
  import '@fontsource/lexend/latin-400.css';
  import '@fontsource/lexend/latin-500.css';
  import '@fontsource/lexend/latin-600.css';
  import '@fontsource/asimovian/latin-400.css';
  import '../app.css';
  import { onMount } from 'svelte';
  import { dev } from '$app/env';
  import { page } from '$app/state';
  import { appearance } from '#lib/appearance.svelte.ts';
  import { applyLook } from '#lib/appearance.ts';
  import BottomNav from '#lib/BottomNav.svelte';
  import MiniPlayer from '#lib/MiniPlayer.svelte';
  import { player } from '#lib/player.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';

  let { children } = $props();

  // One player for the tab (D41): the reading route adopts it, and these bars are the ways back to it. The
  // mini player is the phone's and the iPad's; the laptop has the reader's own panel for that.
  const reading = $derived(page.url.pathname.startsWith('/read/'));
  const laptop = $derived(viewport.layout === 'laptop');
  const mini = $derived(!reading && !laptop && player.doc !== null);
  // The nav is the phone's door to Settings. Every other width gets its door in the library header instead,
  // so the door itself is never missing, only moved (#78).
  const nav = $derived(!reading && viewport.settingsDoor === 'nav');

  onMount(() => {
    // The shell-caching worker (docs/STANDARDS.md 5). It speeds a Home Screen launch and never caches data;
    // the app works without it, so a failed registration is not worth interrupting anyone over. Dev skips it
    // because Kit builds the worker only for production.
    if (!dev && 'serviceWorker' in navigator) {
      void navigator.serviceWorker
        .register('/service-worker.js', { type: 'module' })
        .catch(() => {});
    }
    const stop = viewport.watch();
    void appearance.load();
    // The one teardown that is not a route change: the tab is closing.
    const unload = () => player.destroy();
    window.addEventListener('beforeunload', unload);
    return () => {
      stop();
      window.removeEventListener('beforeunload', unload);
    };
  });

  // The look is set on the root so every screen and the sheets above them read the same variables.
  $effect(() => applyLook(document.documentElement, appearance.effective));
</script>

<div class="app" class:mini class:nav>
  {@render children()}
  {#if mini || nav}
    <div class="bottom-gap" class:mini class:nav aria-hidden="true"></div>
  {/if}
  {#if mini}<MiniPlayer />{/if}
  {#if nav}<BottomNav />{/if}
</div>

<style>
  /* One height for the bars, including the home indicator; the mini player sits on top of the nav and the
     gap under the page is the same sum, so neither covers the last row and they never overlap. */
  .app {
    --app-inset: env(safe-area-inset-bottom);
    --app-mini: calc(4.25rem + var(--app-inset));
    --app-nav: 0rem;
  }

  .app.nav {
    --app-inset: 0rem;
    --app-mini: 4.25rem;
    --app-nav: calc(3.5rem + env(safe-area-inset-bottom));
  }

  .bottom-gap {
    height: 0;
  }

  .bottom-gap.mini {
    height: var(--app-mini);
  }

  .bottom-gap.nav {
    height: var(--app-nav);
  }

  .bottom-gap.mini.nav {
    height: calc(var(--app-mini) + var(--app-nav));
  }
</style>
