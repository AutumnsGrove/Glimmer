<script lang="ts">
  import { onMount } from 'svelte';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import Reader from '#lib/Reader.svelte';
  import Transport from '#lib/Transport.svelte';
  import AppearanceSheet from '#lib/AppearanceSheet.svelte';
  import { appearance } from '#lib/appearance.svelte.ts';
  import ContentsRail from '#lib/ContentsRail.svelte';
  import ContentsSheet from '#lib/ContentsSheet.svelte';
  import ReaderPanel from '#lib/ReaderPanel.svelte';
  import { chapterTitle } from '#lib/chapters.ts';
  import { marks } from '#lib/marks.svelte.ts';
  import { placeOf } from '#lib/bookmarks.ts';
  import Confirm from '#lib/Confirm.svelte';
  import { focus } from '#lib/focus.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';
  import VoiceSheet from '#lib/VoiceSheet.svelte';
  import { Player, RATES } from '#lib/player.svelte.ts';

  const player = new Player();
  let sheet = $state<HTMLDialogElement>();
  let voiceSheet = $state<VoiceSheet>();
  let contents = $state<ContentsSheet>();
  let confirm = $state<Confirm>();
  let removing = $state<string | null>(null);

  onMount(() => {
    focus.load();
    const stopWatching = viewport.watch();
    void player.open(page.params.id!).then(() => {
      // "Add and listen" lands here asking for narration; a document that is already narrated just plays.
      if (page.state.listen && !player.ready) void player.narrate();
    });
    void marks.openDoc(page.params.id!);
    void appearance.openDoc(page.params.id!);
    return () => {
      stopWatching();
      player.destroy();
      appearance.closeDoc();
      marks.closeDoc();
    };
  });

  /**
   * The three widths (PLAN.md): one reader, laid out by the width. Only the laptop adds rails, and only there
   * does the transport move into the right panel; focus mode takes them away again and floats the bar.
   */
  const laptop = $derived(viewport.layout === 'laptop');

  /** The chapter on screen, named only when there are several: a pasted text's one chapter is just its title. */
  const chapter = $derived(
    player.doc && player.doc.chapters.length > 1 ? player.doc.chapters[player.chapter] : null,
  );

  // Where the current word is, and the bookmark already on its sentence: the header's toggle works in the
  // same sentence-and-word space a reading position uses (D37).
  const place = $derived(placeOf(player.words[player.current]));
  const bookmarked = $derived(place ? marks.on(place.chunk) : undefined);

  function toggleBookmark() {
    const at = place;
    if (!at) return;
    if (bookmarked) {
      removing = bookmarked.id;
      confirm?.showModal();
      return;
    }
    void marks.add(at.chunk, at.word);
  }

  function removeBookmark() {
    if (removing) void marks.remove(removing);
    removing = null;
  }

  function keys(e: KeyboardEvent) {
    const t = e.target as HTMLElement;
    if (t.closest('input, textarea, select') || e.metaKey || e.ctrlKey || e.altKey) return;
    // A button handles its own Space and Enter; taking Space here too would toggle twice.
    if (e.key === ' ' && !t.closest('button')) {
      e.preventDefault();
      player.toggle();
    } else if (e.key === 'ArrowRight') {
      player.sentence(1);
    } else if (e.key === 'ArrowLeft') {
      player.sentence(-1);
    } else if (e.key === '[' || e.key === ']') {
      const i = RATES.findIndex((r) => r === player.rate);
      const next = RATES[Math.max(0, Math.min(RATES.length - 1, i + (e.key === ']' ? 1 : -1)))]!;
      player.setRate(next);
    } else if (e.key === 'f' || e.key === 'F') {
      focus.toggle();
    } else if (e.key === 'v' || e.key === 'V') {
      voiceSheet?.open();
    } else if (e.key === 'Escape' && !document.querySelector('dialog[open]')) {
      focus.leave();
    }
  }
</script>

<svelte:head>
  <title>{player.doc?.title ?? 'Reading'} · Vesper</title>
</svelte:head>

<svelte:window onkeydown={keys} />

<div class="shell" class:focus={focus.active} style="--measure: {viewport.measure}px">
  {#if laptop && player.doc && !focus.active}
    <ContentsRail {player} />
  {/if}

  <div class="pane">
    <header>
      {#if laptop}
        {#if !focus.active}
          <p class="crumb">
            {player.doc?.title ?? ''}{#if chapter}
              · Chapter {player.chapter + 1} of {player.doc?.chapters.length}{/if}
          </p>
        {/if}
      {:else}
        <a class="back" href={resolve('/')} aria-label="Back to the library">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
        </a>
        <div class="heading">
          {#if !focus.active}
            <h1>{player.doc?.title ?? ''}</h1>
            {#if chapter}<p>{chapterTitle(chapter)}</p>{/if}
          {/if}
        </div>
        <!-- One chapter needs no contents list, but its marks still need a way in: the sheet is the phone's
             only Marks entry point. -->
        {#if !focus.active && player.doc && (player.doc.chapters.length > 1 || marks.list.length > 0 || marks.error)}
          <button class="contents" aria-label="Contents and marks" onclick={() => contents?.open()}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 7h14M5 12h14M5 17h9" /></svg>
          </button>
        {/if}
      {/if}
      <!-- One button in both states, so activating it keeps focus here. The label names the action, so this is
           not also a toggle: with `aria-pressed` a screen reader would say "Leave focus, pressed" twice over. -->
      <button
        class="mode"
        class:on={focus.active}
        aria-label={focus.active ? 'Leave focus' : 'Focus mode'}
        onclick={() => focus.toggle()}
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="12" cy="12" r="2.6" /><path d="M4 9V5h4M20 9V5h-4M4 15v4h4M20 15v4h-4" />
        </svg>
        {#if focus.active}<span>Leave focus</span>{/if}
      </button>
      {#if !focus.active}
        <button
          class="mark"
          aria-label="Bookmark this place"
          aria-pressed={!!bookmarked}
          disabled={!place || !marks.ready}
          onclick={toggleBookmark}
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 4h10v16l-5-4-5 4z" /></svg>
        </button>
        <button class="aa" aria-label="Appearance" onclick={() => sheet?.showModal()}>Aa</button>
      {/if}
    </header>

    <main>
      {#if player.loading}
        <p class="note" role="status">Opening your document.</p>
      {:else if !player.doc}
        <p class="note" role="alert">{player.error}</p>
        <p class="note"><a href={resolve('/')}>Back to the library</a></p>
      {:else}
        <Reader {player} />
      {/if}
    </main>
  </div>

  {#if laptop && player.doc && !focus.active}
    <ReaderPanel {player} onvoice={() => voiceSheet?.open()} />
  {/if}

  {#if player.doc}
    {#if focus.active}
      <!-- The board fades the text into the ground above the transport (Focus.dc.html). The header's own
           gradient is the top edge, so only the bottom one is drawn here. -->
      <div class="fade bottom" aria-hidden="true"></div>
    {/if}
    <!-- The panel is the transport at the laptop width; the floating bar is for the phone, the iPad and
         focus. Inside the shell so the bar can line up with the measure it is over. -->
    {#if !laptop || focus.active}
      <Transport {player} onvoice={() => voiceSheet?.open()} />
    {/if}
    <AppearanceSheet bind:dialog={sheet} />
    <VoiceSheet bind:this={voiceSheet} {player} />
    <ContentsSheet bind:this={contents} {player} />
    <Confirm
      bind:this={confirm}
      title="Remove bookmark"
      body="This removes the bookmark. Your reading position stays where it is."
      onconfirm={removeBookmark}
    />
  {/if}
</div>

<style>
  .shell {
    min-height: 100dvh;
  }

  .pane {
    min-width: 0;
  }

  @media (min-width: 1280px) {
    .shell {
      display: grid;
      grid-template-columns: 280px minmax(0, 1fr) 340px;
    }

    /* The pane names its own column: the rails are drawn only once there is a document, and auto-placement
       would otherwise put the loading note, or the error, in the 280 px first column. */
    .pane {
      grid-column: 2;
    }

    /* Focus mode keeps the text and the floating bar, so the rails go and the column is the whole width */
    .shell.focus {
      display: block;
    }

    /* With no fixed transport under the pane, the last line needs no room kept for one */
    .shell:not(.focus) main {
      padding-bottom: 4rem;
    }
  }

  header {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem var(--gutter);
    background: linear-gradient(var(--bg) 70%, transparent);
  }

  .back {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-left: -0.75rem;
  }

  .back svg {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: var(--text);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .contents {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-right: -0.5rem;
    border: 0;
    background: transparent;
  }

  .contents svg {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: var(--text);
    stroke-width: 2;
    stroke-linecap: round;
  }

  .heading {
    flex: 1;
    min-width: 0;
  }

  /* The laptop's header names the book and where in it she is, and nothing else: the rail names the chapter */
  .crumb {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-size: 0.8125rem;
    color: var(--text-2);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .aa {
    min-width: var(--target);
    height: var(--target);
    margin-right: -0.5rem;
    border: 0;
    background: transparent;
    font-weight: 600;
  }

  .mark {
    min-width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border: 0;
    background: transparent;
    color: inherit;
  }

  .mark:disabled {
    opacity: 0.4;
  }

  .mark svg {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Filled, not just tinted, so the pressed state is not carried by color alone. */
  .mark[aria-pressed='true'] svg {
    fill: var(--pill);
    stroke: var(--pill);
  }

  .mode {
    min-width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border: 0;
    border-radius: calc(var(--target) / 2);
    background: transparent;
    color: inherit;
  }

  .mode svg {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* In the on state it becomes the board's "Leave focus" pill. Keeping the one node is what holds focus
     (mockups/Focus.dc.html). */
  .mode.on {
    width: auto;
    margin-right: -0.5rem;
    padding: 0 1rem;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    border: 1px solid var(--line);
    background: var(--panel);
    color: var(--text);
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 600;
  }

  h1 {
    font-family: var(--ui);
    font-size: 1rem;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .heading p {
    margin: 0;
    font-size: 0.8125rem;
    color: var(--text-2);
  }

  main {
    /* Room for the transport, so the last line can scroll clear of it */
    padding: 1.5rem 0 16rem;
  }

  .note {
    max-width: calc(var(--measure) + 2 * var(--gutter));
    margin: 0 auto;
    padding: 0 var(--gutter);
    color: var(--text-2);
  }

  /* Fixed, so it sits over the pane and never moves the text. The transport paints above it. */
  .fade {
    position: fixed;
    left: 0;
    right: 0;
    pointer-events: none;
    z-index: 0;
  }

  /* The ground reaches the transport's top edge (it is about 165 px on a phone), and the last stretch
     above it is the fade. */
  .fade.bottom {
    bottom: 0;
    height: 15rem;
    background: linear-gradient(to top, var(--bg) 0 68%, transparent 100%);
  }
</style>
