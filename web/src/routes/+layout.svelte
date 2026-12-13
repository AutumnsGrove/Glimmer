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
  const phone = $derived(viewport.layout === 'phone');
  const laptop = $derived(viewport.layout === 'laptop');
  const mini = $derived(!reading && !laptop && player.doc !== null);
  const nav = $derived(!reading && phone);
  const gap = $derived((mini ? 4.25 : 0) + (nav ? 3.75 : 0));

  onMount(() => {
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

<div class="app" style="--app-nav: {nav ? '3.75rem' : '0rem'}">
  {@render children()}
  {#if !reading && gap > 0}
    <div class="bottom-gap" style="height: {gap}rem" aria-hidden="true"></div>
  {/if}
  {#if mini}<MiniPlayer />{/if}
  {#if nav}<BottomNav />{/if}
</div>
