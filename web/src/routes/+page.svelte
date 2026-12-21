<script lang="ts">
  import Ellipsis from '@lucide/svelte/icons/ellipsis';
  import Play from '@lucide/svelte/icons/play';
  import Plus from '@lucide/svelte/icons/plus';
  import Search from '@lucide/svelte/icons/search';
  import Settings from '@lucide/svelte/icons/settings';
  import { onMount } from 'svelte';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { api, messageOf, type DocumentSummary, type Job } from '#lib/api.ts';
  import AddSheet from '#lib/AddSheet.svelte';
  import Cover from '#lib/Cover.svelte';
  import Confirm from '#lib/Confirm.svelte';
  import LibraryPanel from '#lib/LibraryPanel.svelte';
  import { lastDocument } from '#lib/lastdoc.svelte.ts';
  import { showsReadingNotice } from '#lib/navigation.ts';
  import { player } from '#lib/player.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';
  import {
    FILTERS,
    anyRecording,
    continueWith,
    deleteMessage,
    everyPage,
    kindLabel,
    byline,
    metaLine,
    narrationStatus,
    readFraction,
    recordingByDoc,
    visible,
    type Filter,
  } from '#lib/library.ts';

  let docs = $state<DocumentSummary[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let actionError = $state('');
  let filter = $state<Filter>('all');
  let query = $state('');
  let searching = $state(false);
  let sheet = $state<HTMLDialogElement>();
  let search = $state<HTMLInputElement>();
  let selected = $state('');
  let confirm = $state<Confirm>();
  let pending = $state<DocumentSummary | null>(null);
  // Set while the measurement is in flight, so a second click cannot open the dialog twice.
  let checking = $state(false);
  let confirmBody = $state('');

  const laptop = $derived(viewport.layout === 'laptop');
  // Reading with nothing ever opened opens this shelf with a short line saying so (D62). A book opened since
  // (or remembered from earlier) makes the notice stale, even if the browser goes back to this URL.
  const readingNotice = $derived(
    showsReadingNotice(page.url.searchParams, Boolean(player.doc || lastDocument.id)),
  );

  // What is recording, by book. A job counts for its book whatever the filter hides (#48).
  let recording = $state<Map<string, Job>>(new Map());
  const jobOf = (d: DocumentSummary): Job | null => recording.get(d.id) ?? null;
  const RECORDING_POLL_MS = 5000;

  onMount(() => {
    const stop = viewport.watch();
    void load();
    return stop;
  });

  /** One question for the whole shelf. A failure leaves what was shown: the shelf is not the player. */
  async function refreshRecording() {
    try {
      const next = recordingByDoc((await api.libraryJobs()).jobs);
      // A book that was recording and is not now has changed on the shelf: its counts are new.
      const finished = [...recording.keys()].some((id) => !next.has(id));
      recording = next;
      if (finished) void load();
    } catch {
      // The next tick asks again.
    }
  }

  // Ask every five seconds while anything is recording, and not at all when nothing is.
  $effect(() => {
    if (!anyRecording(recording)) return;
    const timer = setInterval(() => void refreshRecording(), RECORDING_POLL_MS);
    return () => clearInterval(timer);
  });

  async function load() {
    void refreshRecording();
    try {
      // Every page, not the first fifty: search, the pills and Continue all rank against the whole shelf.
      docs = await everyPage(async (cursor) => {
        const page = await api.listDocuments(cursor ?? undefined);
        return { items: page.documents, next: page.next_cursor };
      });
      // The laptop opens on the document she is reading, or the newest one.
      if (laptop && !docs.some((d) => d.id === selected)) {
        selected = continueWith(docs)?.id ?? docs[0]?.id ?? '';
      }
    } catch (e) {
      error = messageOf(e);
    } finally {
      loaded = true;
    }
  }

  const resume = $derived(continueWith(docs));
  // Continue is shown only on the plain shelf, and there the document is not listed a second time.
  const showResume = $derived(resume !== null && filter === 'all' && query.trim() === '');
  const shown = $derived(
    visible(docs, filter, query).filter((d) => !(showResume && d.id === resume?.id)),
  );
  const inFilter = $derived(visible(docs, filter, query));
  const chosen = $derived(docs.find((d) => d.id === selected) ?? null);

  // The panel never points at a document the current filter hides.
  $effect(() => {
    if (!laptop) return;
    if (inFilter.length === 0) {
      if (selected) selected = '';
    } else if (!inFilter.some((d) => d.id === selected)) {
      selected = inFilter[0]!.id;
    }
  });

  function toggleSearch() {
    searching = !searching;
    if (searching) queueMicrotask(() => search?.focus());
    else query = '';
  }

  function open(doc: DocumentSummary) {
    if (laptop) selected = doc.id;
  }

  /** Ask what a delete would remove, then show the measured confirmation. */
  async function askDelete(doc: DocumentSummary) {
    if (checking) return;
    checking = true;
    actionError = '';
    try {
      const res = await api.deleteDocument(doc.id);
      if (res.removed) {
        removed(doc.id);
        return;
      }
      pending = doc;
      confirmBody = deleteMessage(res.would_remove!);
      confirm?.showModal();
    } catch (e) {
      actionError = messageOf(e);
    } finally {
      checking = false;
    }
  }

  async function doDelete() {
    const doc = pending;
    if (!doc) return;
    pending = null;
    try {
      await api.deleteDocument(doc.id, true);
      removed(doc.id);
    } catch (e) {
      actionError = messageOf(e);
    }
  }

  /** A deleted document leaves the shelf, the laptop's selection, the player and the Reading memory. */
  function removed(id: string) {
    docs = docs.filter((d) => d.id !== id);
    if (selected === id) selected = '';
    lastDocument.forget(id);
    player.forget(id);
  }
</script>

<svelte:head>
  <title>Library · Glimmer</title>
  <meta name="description" content="A book that reads to you, and shows you where it is." />
</svelte:head>

<main class:laptop>
  <section class="shelf">
    <header>
      <h1>Library</h1>
      <button class="icon" aria-label="Search" aria-pressed={searching} onclick={toggleSearch}>
        <Search />
      </button>
      {#if viewport.settingsDoor === 'header'}
        <!-- The iPad and the laptop draw no bottom nav, so this is their only way to Settings (#78). It sits
             in the header row with search and add, which is where the boards put it. -->
        <a class="icon" href={resolve('/settings')} aria-label="Settings">
          <Settings />
        </a>
      {/if}
      <button class="add" aria-label="Add something" onclick={() => sheet?.showModal()}>
        <Plus />
        <span class="add-word">Add something</span>
      </button>
    </header>

    {#if readingNotice}
      <p class="notice" role="status">Nothing is open yet. Pick something to start reading.</p>
    {/if}

    {#if searching}
      <input
        class="search"
        type="search"
        bind:this={search}
        bind:value={query}
        placeholder="Search your library"
        aria-label="Search your library"
        autocomplete="off"
      />
    {/if}

    <div class="pills" role="group" aria-label="Show">
      {#each FILTERS as f (f.id)}
        <button
          aria-pressed={filter === f.id}
          class:on={filter === f.id}
          onclick={() => (filter = f.id)}
        >
          {f.label}
        </button>
      {/each}
    </div>

    {#if actionError}
      <p class="note error" role="alert">{actionError}</p>
    {/if}

    {#if error}
      <p class="note error" role="alert">{error}</p>
    {:else if !loaded}
      <p class="note" role="status">Looking for your documents.</p>
    {:else if docs.length === 0}
      <div class="empty">
        <p>Nothing here yet. Add some text and it will wait for you.</p>
        <button class="primary" onclick={() => sheet?.showModal()}>Add something</button>
      </div>
    {:else if laptop}
      {#if inFilter.length === 0}
        <p class="note">Nothing matches that. Try another filter or clear the search.</p>
      {:else}
        <!-- The grid is the whole shelf, including the document Continue would name: the selected card is the
             one being shown in the panel. -->
        <div class="grid">
          {#each inFilter as doc (doc.id)}
            <button class="card" class:on={doc.id === selected} onclick={() => open(doc)}>
              <Cover id={doc.id} title={doc.title} fill />
              <span class="card-name">{doc.title}</span>
              <span class="card-meta">{kindLabel(doc.source)}</span>
              <span class="card-meta">{narrationStatus(doc, jobOf(doc))}</span>
            </button>
          {/each}
        </div>
      {/if}
    {:else}
      {#if resume && showResume}
        <section class="continue" aria-labelledby="continue">
          <Cover id={resume.id} title={resume.title} />
          <div class="body">
            <p id="continue" class="eyebrow">Continue</p>
            <h2>{resume.title}</h2>
            <p class="meta">{metaLine(resume, jobOf(resume))}</p>
            <div class="foot">
              <div class="bar" aria-hidden="true">
                <span style="width: {readFraction(resume) * 100}%"></span>
              </div>
              <a class="resume" href={resolve('/read/[id]', { id: resume.id })}>
                <Play />
                Resume
              </a>
            </div>
          </div>
          <button
            class="more"
            aria-label={`Actions for ${resume.title}`}
            onclick={() => void askDelete(resume)}
          >
            <Ellipsis />
          </button>
        </section>
      {/if}

      {#if shown.length === 0 && !showResume}
        <p class="note">Nothing matches that. Try another filter or clear the search.</p>
      {:else}
        <ul>
          {#each shown as doc (doc.id)}
            <li>
              <a href={resolve('/read/[id]', { id: doc.id })}>
                <Cover id={doc.id} title={doc.title} small />
                <span class="text">
                  <span class="name">{doc.title}</span>
                  {#if byline(doc)}<span class="byline">{byline(doc)}</span>{/if}
                  <span class="meta">{metaLine(doc, jobOf(doc))}</span>
                  {#if doc.progress}
                    <span class="bar" aria-hidden="true">
                      <span style="width: {readFraction(doc) * 100}%"></span>
                    </span>
                  {/if}
                </span>
              </a>
              <button
                class="more"
                aria-label={`Actions for ${doc.title}`}
                onclick={() => void askDelete(doc)}
              >
                <Ellipsis />
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  </section>

  {#if laptop && chosen}
    <LibraryPanel
      doc={chosen}
      ondelete={() => void askDelete(chosen)}
      onnarrate={() => void refreshRecording()}
    />
  {/if}
</main>

<AddSheet bind:dialog={sheet} />
<Confirm
  bind:this={confirm}
  title="Delete this document"
  body={confirmBody}
  confirmLabel="Delete"
  onconfirm={() => void doDelete()}
  onclose={() => (pending = null)}
/>

<style>
  main {
    max-width: 36rem;
    margin: 0 auto;
    padding: 1.25rem var(--gutter) 4rem;
    display: grid;
    /* The column may shrink: an auto track sizes to the widest child's content (the pills' full row), which
       overflows a 320 px phone. */
    grid-template-columns: minmax(0, 1fr);
    gap: 1.25rem;
    align-content: start;
  }

  .shelf {
    min-width: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1.25rem;
    align-content: start;
  }

  header {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  h1 {
    flex: 1;
    font-family: var(--accent-face);
    font-weight: 400;
    font-size: 2.25rem;
  }

  .icon,
  .add {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border: 0;
    background: transparent;
  }

  .add {
    width: auto;
    min-width: 3rem;
    height: 3rem;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-left: 0.5rem;
    padding: 0 0.875rem;
    border-radius: 999px;
    background: var(--pill);
    color: var(--pill-ink);
    font-weight: 600;
  }

  .add-word {
    display: none;
  }

  .icon :global(svg),
  .add :global(svg),
  .more :global(svg),
  .resume :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: var(--text);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .add :global(svg) {
    stroke: var(--pill-ink);
  }

  .search {
    width: 100%;
    min-height: var(--target);
    padding: 0.5rem 1rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--panel);
  }

  .pills {
    display: flex;
    gap: 0.5rem;
    overflow-x: auto;
    scrollbar-width: none;
    /* The ring of a focused pill is not clipped by the scroller */
    padding: 0.25rem;
    margin: -0.25rem;
  }

  .pills button {
    flex: none;
    min-height: var(--target);
    padding: 0 1.25rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: transparent;
    font-weight: 500;
  }

  .pills button.on {
    border-color: transparent;
    background: var(--text);
    color: var(--bg);
    font-weight: 600;
  }

  .note {
    margin: 0;
    color: var(--text-2);
  }

  .notice {
    margin: 0;
    padding: 0.75rem 1rem;
    border-radius: 1rem;
    background: var(--panel);
    box-shadow: inset 0 1px 0 var(--edge);
    color: var(--text-2);
    font-size: 0.875rem;
    line-height: 1.5;
  }

  .error {
    color: var(--danger);
  }

  .empty {
    display: grid;
    gap: 1rem;
    justify-items: start;
    color: var(--text-2);
  }

  .empty p {
    margin: 0;
  }

  .primary {
    min-height: 3.25rem;
    padding: 0 1.75rem;
    border: 0;
    border-radius: 999px;
    background: var(--pill);
    color: var(--pill-ink);
    font-weight: 600;
  }

  .continue {
    position: relative;
    display: flex;
    gap: 1rem;
    padding: 1rem;
    border: 1px solid var(--line);
    border-radius: 1.5rem;
    background: var(--panel);
  }

  .continue .body {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.25rem;
    align-content: start;
  }

  .eyebrow {
    margin: 0;
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--text-2);
  }

  h2 {
    font-family: var(--ui);
    font-size: 1.25rem;
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .meta {
    margin: 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  /* The line fills the space the pill does not: stacked, the two fought for the card's height, and the pill at
     the full width of the column was more weight than one word needs. It wraps on a narrow phone because the
     pill cannot shrink below its label: without the wrap it went out of the card at 360 px and off the screen
     at 320. */
  .foot {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    margin-top: 0.375rem;
  }

  .bar {
    /* A zero basis, so line breaking does not reserve room the bar does not need, and a floor of the board's own
       24 px so the bar cannot shrink to a sliver before the row wraps: below about 355 px the line wraps and the
       bar takes the whole first row instead. */
    flex: 1 1 0;
    min-width: 1.5rem;
    height: 0.25rem;
    border-radius: 999px;
    background: var(--line);
    overflow: hidden;
  }

  .bar span {
    display: block;
    height: 100%;
    background: var(--pill);
  }

  .resume {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    min-height: var(--target);
    padding: 0 1.25rem;
    border-radius: 999px;
    background: var(--pill);
    color: var(--pill-ink);
    font-weight: 600;
    text-decoration: none;
  }

  .resume :global(svg) {
    width: 1rem;
    height: 1rem;
    fill: var(--pill-ink);
    stroke: var(--pill-ink);
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  li {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  li + li {
    border-top: 1px solid var(--line);
  }

  li a {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 1rem;
    min-height: 5.5rem;
    padding: 0.75rem 0;
    color: var(--text);
    text-decoration: none;
  }

  .continue .more {
    align-self: flex-start;
    margin: -0.25rem -0.25rem 0 0;
  }

  .more {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    border: 0;
    background: transparent;
    color: var(--text-2);
  }

  .more :global(svg) {
    width: 1.375rem;
    height: 1.375rem;
    fill: currentColor;
    stroke: currentColor;
  }

  .text {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.125rem;
  }

  .name {
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .byline {
    font-size: 0.8125rem;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }

  /* The laptop's shelf (mockups/LibraryLaptop.dc.html): a grid of covers beside the selected document's panel.
     The grid is the list; the panel is the detail. */
  @media (min-width: 1280px) {
    .add-word {
      display: inline;
    }

    main.laptop {
      max-width: none;
      width: 100%;
      margin: 0;
      padding: 0;
      grid-template-columns: minmax(0, 1fr) 380px;
      gap: 0;
      align-content: stretch;
    }

    .laptop .shelf {
      max-width: 56rem;
      width: 100%;
      margin: 0 auto;
      padding: 1.5rem 2rem 4rem;
    }

    .grid {
      display: grid;
      grid-template-columns: repeat(4, minmax(0, 1fr));
      gap: 1.5rem 1.25rem;
    }

    .card {
      display: grid;
      gap: 0.25rem;
      padding: 0;
      border: 0;
      background: transparent;
      color: var(--text);
      text-align: left;
      font-family: var(--ui);
    }

    .card :global(.cover) {
      margin-bottom: 0.375rem;
    }

    /* The selected card is a ring, not a color alone, and it never shifts the grid. */
    .card.on :global(.cover) {
      outline: 2px solid var(--pill);
      outline-offset: 2px;
    }

    .card-name {
      font-weight: 600;
      overflow-wrap: anywhere;
    }

    .card-meta {
      font-size: 0.75rem;
      color: var(--text-2);
    }
  }
  @media (max-width: 22.5rem) {
    h1 {
      /* "Library" in the display face is wide: at 320 px it needs a smaller size to leave room for the
         search and add buttons. */
      font-size: 1.25rem;
    }
  }
</style>
