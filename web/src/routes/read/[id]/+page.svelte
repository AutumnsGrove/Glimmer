<script lang="ts">
  import Bookmark from '@lucide/svelte/icons/bookmark';
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import Focus from '@lucide/svelte/icons/focus';
  import TextAlignStart from '@lucide/svelte/icons/text-align-start';
  import X from '@lucide/svelte/icons/x';
  import { onMount, untrack } from 'svelte';
  import { replaceState } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import Reader from '#lib/Reader.svelte';
  import Transport from '#lib/Transport.svelte';
  import AppearanceSheet from '#lib/AppearanceSheet.svelte';
  import { appearance } from '#lib/appearance.svelte.ts';
  import ContentsRail from '#lib/ContentsRail.svelte';
  import ContentsSheet from '#lib/ContentsSheet.svelte';
  import ReaderPanel from '#lib/ReaderPanel.svelte';
  import { addressFor, chapterFrom, chapterTitle, placeFrom } from '#lib/chapters.ts';
  import { CHUNK } from '#lib/timeline.ts';
  import { bookmarks } from '#lib/bookmarks.svelte.ts';
  import { lastDocument } from '#lib/lastdoc.svelte.ts';
  import { placeOf } from '#lib/bookmarks.ts';
  import { annotations } from '#lib/annotations.svelte.ts';
  import type { MarkColor } from '#lib/api.ts';
  import MarkMenu from '#lib/MarkMenu.svelte';
  import NoteSheet from '#lib/NoteSheet.svelte';
  import Confirm from '#lib/Confirm.svelte';
  import { focus } from '#lib/focus.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';
  import VoiceSheet from '#lib/VoiceSheet.svelte';
  import { player, RATES } from '#lib/player.svelte.ts';

  let sheet = $state<HTMLDialogElement>();
  let voiceSheet = $state<VoiceSheet>();
  let contents = $state<ContentsSheet>();
  let confirm = $state<Confirm>();
  let reader = $state<Reader>();
  let noteSheet = $state<NoteSheet>();
  let confirmTitle = $state('');
  let confirmBody = $state('');
  let confirmLabel = $state('Remove');
  let confirmAction: (() => void) | null = null;

  interface MenuState {
    mode: 'new' | 'edit';
    x: number;
    y: number;
    below: boolean;
    start: number;
    end: number;
    id?: string;
    text: string;
    color: MarkColor;
    note: string;
  }
  interface NoteTarget {
    start: number;
    end: number;
    quote: string;
    color: MarkColor;
    note: string;
    id?: string;
  }
  let menu = $state<MenuState | null>(null);
  let note = $state<NoteTarget | null>(null);

  onMount(() => {
    focus.load();
    const stopWatching = viewport.watch();
    // `?chapter=3` is a link that names a chapter, which is how a chapter row on the shelf, a bookmark or a
    // pasted link lands where it points; `&chunk=146&word=2` names a sentence and a word in it. A link says where
    // to open, never to listen, and does not move her saved position. Junk falls back to where she left off.
    const asked = chapterFrom(page.url.searchParams.get('chapter'));
    const place = placeFrom(page.url.searchParams.get('chunk'), page.url.searchParams.get('word'));
    void player.open(page.params.id!, asked, place).then(() => {
      // A document that no longer exists must not stay the shell's Reading target.
      if (!player.doc && player.error) lastDocument.forget(page.params.id!);
      // "Add and listen" lands here asking for narration; a document that is already narrated just plays.
      if (page.state.listen && !player.ready) void player.narrate();
    });
    void bookmarks.openDoc(page.params.id!);
    void annotations.openDoc(page.params.id!);
    void appearance.openDoc(page.params.id!);
    return () => {
      stopWatching();
      // The player outlives this route: it keeps playing, and the mini player takes over (D41). Only the
      // document's own look and marks are put away.
      appearance.closeDoc();
      bookmarks.closeDoc();
      annotations.closeDoc();
    };
  });

  /**
   * The three widths (PLAN.md): one reader, laid out by the width. Only the laptop adds rails, and only there
   * does the transport move into the right panel; focus mode takes them away again and floats the bar.
   */
  const laptop = $derived(viewport.layout === 'laptop');

  // The address bar follows where she is, so the URL of a book always says so and can be sent on: the chapter on
  // screen, and the sentence the current word is in. `replaceState`, not `pushState`: turning a page is not a new
  // page, and Back still leaves the book. The sentence, not the word, so it changes a few times a minute and not
  // several times a second. A one-chapter document names no chapter.
  //
  // What the address says now is read from the browser, not from `page.url`: `replaceState` changes the address
  // and `page.state` but leaves `page.url` at the last real navigation, so a guard that read it never saw its own
  // write, ran again, wrote again, and froze the tab for a book opened without a `?chapter=`. Nothing here depends
  // on the page's URL or state, only on where she is.
  $effect(() => {
    const doc = player.doc;
    const at = player.chapter;
    if (!doc) return;
    const w = player.words[player.current];
    const chunk = w ? w[CHUNK] : null;
    untrack(() => {
      // Effects do not run on the server, so `window` is the browser's own.
      const url = addressFor(
        doc.chapters.length > 1 ? at : null,
        chunk,
        new URLSearchParams(window.location.search),
      );
      if (url === null) return;
      // The route is resolved; the query is not part of it, and the lint rule does not look through the template
      // to find the resolve().
      // eslint-disable-next-line svelte/no-navigation-without-resolve
      void replaceState(`${resolve('/read/[id]', { id: doc.id })}${url}`, page.state);
    });
  });

  /** The chapter on screen, named only when there are several: a pasted text's one chapter is just its title. */
  const chapter = $derived(
    player.doc && player.doc.chapters.length > 1 ? player.doc.chapters[player.chapter] : null,
  );

  // Where the current word is, and the bookmark already on its sentence: the header's toggle works in the
  // same sentence-and-word space a reading position uses (D37).
  const place = $derived(placeOf(player.words[player.current]));
  const bookmarked = $derived(place ? bookmarks.on(place.chunk) : undefined);
  // A write that fails after the menu has closed would otherwise have nowhere to say so.
  const writeError = $derived(annotations.writeError || bookmarks.writeError);

  function openConfirm(title: string, body: string, label: string, action: () => void) {
    confirmTitle = title;
    confirmBody = body;
    confirmLabel = label;
    confirmAction = action;
    confirm?.showModal();
  }

  function toggleBookmark() {
    const at = place;
    if (!at) return;
    if (bookmarked) {
      // The id is captured here, not read when the confirm is accepted: the player keeps playing while the
      // dialog is open, and `bookmarked` follows it.
      const id = bookmarked.id;
      openConfirm(
        'Remove bookmark',
        'This removes the bookmark. Your reading position stays where it is.',
        'Remove',
        () => void bookmarks.remove(id),
      );
      return;
    }
    void bookmarks.add(at.chunk, at.word);
  }

  // ---- marks ---------------------------------------------------------------------------------------------

  /** Where to put a floating menu: above the selection, or below it when it is near the top of the window. */
  function anchor(rect: DOMRect, wide: boolean): { x: number; y: number; below: boolean } {
    const half = Math.min(wide ? 220 : 150, window.innerWidth / 2 - 8);
    const x = Math.max(
      half + 8,
      Math.min(window.innerWidth - half - 8, rect.left + rect.width / 2),
    );
    // Near the top there is no room above, so the menu goes below the selection instead of off-screen.
    const below = rect.top < 160;
    return { x, y: below ? rect.bottom : rect.top, below };
  }

  function onselect(range: { start: number; end: number }, text: string, rect: DOMRect) {
    if (document.querySelector('dialog[open]')) return;
    menu = {
      mode: 'new',
      ...anchor(rect, false),
      start: range.start,
      end: range.end,
      text,
      color: annotations.lastColor,
      note: '',
    };
  }

  function onmark(id: string, rect: DOMRect) {
    const a = annotations.list.find((x) => x.id === id);
    if (!a) return;
    menu = {
      mode: 'edit',
      ...anchor(rect, true),
      start: a.start,
      end: a.end,
      id: a.id,
      text: a.quote,
      color: a.color,
      note: a.note,
    };
  }

  function closeMenu(clear = true) {
    menu = null;
    if (clear) {
      window.getSelection()?.removeAllRanges();
      reader?.resetSelection();
    }
  }

  async function highlight() {
    const m = menu;
    if (!m || m.mode !== 'new') return;
    closeMenu();
    await annotations.add(m.start, m.end, annotations.lastColor);
  }

  function openNote() {
    const m = menu;
    if (!m) return;
    closeMenu(false);
    note = { start: m.start, end: m.end, quote: m.text, color: m.color, note: m.note, id: m.id };
    noteSheet?.open(m.text, m.color, m.note, !!m.id);
  }

  async function copyMark() {
    const text = menu?.text;
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      // A clipboard the browser refuses is not worth an error over.
    }
    closeMenu();
  }

  async function setColor(c: MarkColor) {
    const m = menu;
    if (!m?.id) return;
    closeMenu();
    await annotations.patch(m.id, { color: c });
  }

  function removeMark() {
    const id = menu?.id;
    closeMenu();
    if (!id) return;
    openConfirm(
      'Remove highlight',
      'This removes the highlight and its note. The text stays where it is.',
      'Remove',
      () => void annotations.remove(id),
    );
  }

  async function saveNote(text: string, color: MarkColor) {
    const n = note;
    note = null;
    if (!n) return;
    if (n.id) await annotations.patch(n.id, { note: text, color });
    else await annotations.add(n.start, n.end, color, text);
  }

  function deleteNote() {
    const n = note;
    if (!n?.id) return;
    openConfirm(
      'Delete note',
      'This removes the highlight and its note. The text stays where it is.',
      'Delete',
      () => {
        void annotations.remove(n.id!);
        noteSheet?.close();
        note = null;
      },
    );
  }

  // A click outside the menu closes it, so it never floats over the page with no selection behind it.
  function away(e: PointerEvent) {
    if (!menu) return;
    if ((e.target as HTMLElement).closest('.menu')) return;
    closeMenu();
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
    } else if (e.key === 'h' || e.key === 'H') {
      const r = reader?.selectionRange();
      if (r) {
        closeMenu();
        void annotations.add(r.start, r.end, annotations.lastColor);
      }
    } else if (e.key === 'n' || e.key === 'N') {
      const r = reader?.selectionRange();
      if (r) {
        const color = annotations.lastColor;
        reader?.resetSelection();
        closeMenu(false);
        note = { start: r.start, end: r.end, quote: r.text, color, note: '' };
        noteSheet?.open(r.text, color, '', false);
      }
    } else if (e.key === 'Escape') {
      if (menu) closeMenu();
      else if (!document.querySelector('dialog[open]')) focus.leave();
    }
  }
</script>

<svelte:head>
  <title>{player.doc?.title ?? 'Reading'} · Glimmer</title>
</svelte:head>

<svelte:window onkeydown={keys} onpointerdown={away} />

<div class="shell" class:focus={focus.active} style="--measure: {viewport.measure}px">
  {#if writeError}
    <div class="write-error" role="alert">
      <span>{writeError}</span>
      <button
        aria-label="Dismiss"
        onclick={() => {
          annotations.writeError = '';
          bookmarks.writeError = '';
        }}
      >
        <X />
      </button>
    </div>
  {/if}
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
          <ChevronLeft />
        </a>
        <div class="heading">
          {#if !focus.active}
            <h1>{player.doc?.title ?? ''}</h1>
            {#if chapter}<p>{chapterTitle(chapter)}</p>{/if}
          {/if}
        </div>
        <!-- Every document gets this way in, even a one-chapter article with no marks: the sheet holds the Book
             tab too, where narration, the paid voice switch and re-narrate live. Hiding the button on a short
             link made those controls unreachable. -->
        {#if !focus.active && player.doc}
          <button
            class="contents"
            aria-label="Contents, marks and book"
            onclick={() => contents?.open()}
          >
            <TextAlignStart />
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
        <Focus />
        {#if focus.active}<span>Leave focus</span>{/if}
      </button>
      {#if !focus.active}
        <button
          class="mark"
          aria-label="Bookmark this place"
          aria-pressed={!!bookmarked}
          disabled={!place || !bookmarks.ready}
          onclick={toggleBookmark}
        >
          <Bookmark />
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
        <Reader bind:this={reader} {player} {onselect} {onmark} />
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
    {#if menu}
      <MarkMenu
        mode={menu.mode}
        x={menu.x}
        y={menu.y}
        below={menu.below}
        color={menu.color}
        onhighlight={highlight}
        onnote={openNote}
        oncopy={() => void copyMark()}
        oncolor={(c) => void setColor(c)}
        onremove={removeMark}
      />
    {/if}
    <NoteSheet bind:this={noteSheet} onsave={(t, c) => void saveNote(t, c)} ondelete={deleteNote} />
    <Confirm
      bind:this={confirm}
      title={confirmTitle}
      body={confirmBody}
      {confirmLabel}
      onconfirm={() => {
        confirmAction?.();
        confirmAction = null;
      }}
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
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    /* The installed app paints under the status bar, so a header stuck at 0 would sit behind the clock. It
       reaches up over the inset body already keeps and pads it back: the same place at rest, clear when stuck. */
    margin-top: calc(-1 * env(safe-area-inset-top));
    padding: calc(0.5rem + env(safe-area-inset-top)) var(--gutter) 0.5rem;
    background: linear-gradient(var(--bg) calc(100% - 1.125rem), transparent);
  }

  .back {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    margin-left: -0.75rem;
  }

  .back :global(svg) {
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

  .contents :global(svg) {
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

  .mark :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* Filled, not just tinted, so the pressed state is not carried by color alone. */
  .mark[aria-pressed='true'] :global(svg) {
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

  .mode :global(svg) {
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

  /* A failed write says so over the pane, because the menu and the selection are gone by then. */
  .write-error {
    position: fixed;
    left: 50%;
    bottom: 12rem;
    z-index: 6;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    max-width: min(90vw, 32rem);
    padding: 0.25rem 0.25rem 0.25rem 0.875rem;
    transform: translateX(-50%);
    border: 1px solid var(--line);
    border-radius: 0.75rem;
    background: var(--panel);
    color: var(--danger);
    font-size: 0.875rem;
    line-height: 1.4;
    box-shadow: 0 10px 28px oklch(0.1 0.03 295 / 0.4);
  }

  .write-error button {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: var(--text-2);
  }

  .write-error :global(svg) {
    width: 1.1rem;
    height: 1.1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
  }
</style>
