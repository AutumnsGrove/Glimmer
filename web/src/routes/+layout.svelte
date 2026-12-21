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
  import { lastDocument } from '#lib/lastdoc.svelte.ts';
  import MiniPlayer from '#lib/MiniPlayer.svelte';
  import NavRail from '#lib/NavRail.svelte';
  import { player } from '#lib/player.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';

  let { children } = $props();

  // One player for the tab (D41): the reading route adopts it, and these bars are the ways back to it. The
  // mini player is the phone's and the iPad's; the laptop has the reader's own panel for that.
  const reading = $derived(page.url.pathname.startsWith('/read/'));
  const laptop = $derived(viewport.layout === 'laptop');
  const mini = $derived(!reading && !laptop && player.doc !== null);
  // Library, Reading and Settings are always present on the phone's island and the laptop's rail. The iPad
  // keeps Settings in its header and draws neither bar (D62).
  const nav = $derived(!reading && viewport.settingsDoor === 'nav');
  const rail = $derived(!reading && viewport.settingsDoor === 'rail');
  const fade = $derived(nav || mini);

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
    lastDocument.load();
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

  // Remember what Reading opens (D62), across reloads and Home Screen launches.
  $effect(() => {
    const id = player.doc?.id;
    if (id) lastDocument.remember(id);
  });
</script>

<div class="app" class:nav class:mini class:rail data-layout={viewport.layout}>
  <div class="content">
    {@render children()}
  </div>
  {#if fade}
    <div class="fade" aria-hidden="true"></div>
  {/if}
  {#if mini || nav}
    <div class="bottom-gap" aria-hidden="true"></div>
  {/if}
  {#if mini}<MiniPlayer />{/if}
  {#if nav}<BottomNav />{/if}
  {#if rail}<NavRail />{/if}
</div>

<style>
  /* The floating bars and the clearance they ask for: the phone's island sits at the bottom and the mini player
     floats above it, and the iPad's mini player floats at the bottom centre with no bar at all. */
  .app {
    --app-inset: env(safe-area-inset-bottom);
    --nav-bottom: calc(1.375rem + var(--app-inset));
    --nav-height: 4rem;
    --mini-height: 3.875rem;
    --mini-gap: 0.75rem;
    --mini-bottom: calc(1.625rem + var(--app-inset));
    --rail-width: 5.25rem;
    --bottom-gap: 0rem;
  }

  .app.nav {
    --mini-bottom: calc(var(--nav-bottom) + var(--nav-height) + var(--mini-gap));
    --bottom-gap: calc(var(--nav-bottom) + var(--nav-height) + 0.5rem);
  }

  /* Mini is declared after nav so on the phone the combined clearance wins over the bar alone. */
  .app.mini {
    --bottom-gap: calc(var(--mini-bottom) + var(--mini-height) + 0.5rem);
  }

  .app.rail .content {
    padding-left: var(--rail-width);
  }

  .bottom-gap {
    height: var(--bottom-gap);
  }

  /* The fade under the floating chrome, the one gradient outside a book's own colour (DESIGN.md 4). */
  .fade {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 10;
    height: 8.125rem;
    pointer-events: none;
    background: linear-gradient(transparent, var(--bg) 68%);
  }
</style>
