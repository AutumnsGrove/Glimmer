<script lang="ts">
  import BookOpenText from '@lucide/svelte/icons/book-open-text';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import Ellipsis from '@lucide/svelte/icons/ellipsis';
  import Play from '@lucide/svelte/icons/play';
  import Plus from '@lucide/svelte/icons/plus';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import Search from '@lucide/svelte/icons/search';
  import Settings from '@lucide/svelte/icons/settings';
  import X from '@lucide/svelte/icons/x';
  import { onMount } from 'svelte';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { appearance } from '#lib/appearance.svelte.ts';
  import { pillHue } from '#lib/appearance.ts';
  import { api, messageOf, type DocumentSummary, type Job } from '#lib/api.ts';
  import AddSheet from '#lib/AddSheet.svelte';
  import BookSheet from '#lib/BookSheet.svelte';
  import Confirm from '#lib/Confirm.svelte';
  import Cover from '#lib/Cover.svelte';
  import LibraryPanel from '#lib/LibraryPanel.svelte';
  import { lastDocument } from '#lib/lastdoc.svelte.ts';
  import OriginIcon from '#lib/OriginIcon.svelte';
  import { showsReadingNotice } from '#lib/navigation.ts';
  import { player } from '#lib/player.svelte.ts';
  import { viewport } from '#lib/viewport.svelte.ts';
  import {
    FILTERS,
    anyRecording,
    articleMeta,
    byOrigin,
    byline,
    continueWith,
    coverHue,
    deleteMessage,
    everyPage,
    inOrigin,
    isArticle,
    isLiveStatus,
    kindLabel,
    lengthLabel,
    originChips,
    originHue,
    originLabel,
    originValue,
    readFraction,
    recordingByDoc,
    sectionHeading,
    shelfStatus,
    tintHue,
    visible,
    type Filter,
    type OriginFilter,
  } from '#lib/library.ts';

  let docs = $state<DocumentSummary[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let actionError = $state('');
  let origin = $state<OriginFilter>('mine');
  let status = $state<Filter>('all');
  let query = $state('');
  let searching = $state(false);
  let sheet = $state<HTMLDialogElement>();
  let bookSheet = $state<BookSheet>();
  let search = $state<HTMLInputElement>();
  let selected = $state('');
  let confirm = $state<Confirm>();
  let pending = $state<DocumentSummary | null>(null);
  // Set while the measurement is in flight, so a second click cannot open the dialog twice.
  let checking = $state(false);
  let confirmBody = $state('');

  const laptop = $derived(viewport.layout === 'laptop');
  const ipad = $derived(viewport.layout === 'ipad');
  const phone = $derived(viewport.layout === 'phone');
  const pill = $derived(pillHue(appearance.effective.pill));

  // Reading with nothing ever opened opens this shelf with a short line saying so (D62). A book opened since
  // (or remembered from earlier) makes the notice stale, even if the browser goes back to this URL.
  const readingNotice = $derived(
    showsReadingNotice(page.url.searchParams, Boolean(player.doc || lastDocument.id)),
  );

  // What is recording, by book. A job counts for its book whatever the origin view hides (#48).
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
    error = '';
    if (docs.length === 0) loaded = false;
    void refreshRecording();
    try {
      // Every page, not the first fifty: search, the origin chips and Continue all rank against the whole shelf.
      docs = await everyPage(async (cursor) => {
        const page = await api.listDocuments(cursor ?? undefined);
        return { items: page.documents, next: page.next_cursor };
      });
    } catch (e) {
      error = messageOf(e);
    } finally {
      loaded = true;
    }
  }

  const chips = $derived(originChips(docs));
  const viewDocs = $derived(byOrigin(docs, origin));
  const matched = $derived(visible(docs, status, query, origin));
  // Continue is a book's card, so an app's article never becomes one (board C2 has no article hero).
  const resumable = $derived(viewDocs.filter((d) => !isArticle(d)));
  const resume = $derived(continueWith(resumable));
  const showResume = $derived(
    resume !== null &&
      status === 'all' &&
      query.trim() === '' &&
      matched.some((d) => d.id === resume.id),
  );
  const shown = $derived(
    laptop || !showResume ? matched : matched.filter((d) => d.id !== resume?.id),
  );
  const sectionTitle = $derived(sectionHeading(origin));
  const emptyOrigin = $derived(docs.length > 0 && viewDocs.length === 0);
  const noMatches = $derived(docs.length > 0 && viewDocs.length > 0 && matched.length === 0);
  const articleView = $derived(origin.startsWith('app:'));
  const rowsView = $derived(origin === 'all');
  const chosen = $derived(docs.find((d) => d.id === selected) ?? null);

  const resumePercent = $derived(resume ? Math.round(readFraction(resume) * 100) : 0);
  const resumeChapter = $derived((resume?.progress?.chapter ?? 0) + 1);
  const heroHue = $derived(resume ? tintHue(coverHue(resume.id), pill) : 0);

  // Keep the view honest after a deletion or a refresh takes the last document out of an app's view.
  $effect(() => {
    if (origin === 'all' || origin === 'mine') return;
    if (!docs.some((d) => inOrigin(d, origin))) origin = 'mine';
  });

  // The panel never points at a document the current filters hide.
  $effect(() => {
    if (!laptop) return;
    if (matched.length === 0) {
      selected = '';
    } else if (!matched.some((d) => d.id === selected)) {
      selected = continueWith(matched)?.id ?? matched[0]!.id;
    }
  });

  function toggleSearch() {
    searching = !searching;
    if (searching) queueMicrotask(() => search?.focus());
    else query = '';
  }

  function clearSearch() {
    query = '';
    searching = false;
  }

  /** On the laptop a card selects the detail panel; on a phone or iPad it opens the document's own sheet. */
  function open(doc: DocumentSummary) {
    if (laptop) selected = doc.id;
    else bookSheet?.open(doc);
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

<main class:laptop class:ipad class:phone>
  <section class="shelf">
    <header class="top">
      <h1>Library</h1>
      {#if laptop}
        <label class="search-field">
          <Search />
          <input
            bind:value={query}
            type="search"
            placeholder="Search your library"
            aria-label="Search your library"
            autocomplete="off"
          />
        </label>
      {:else}
        <button
          class="ic"
          class:fill={searching}
          aria-label="Search"
          aria-pressed={searching}
          onclick={toggleSearch}
        >
          <Search />
        </button>
        {#if viewport.settingsDoor === 'header'}
          <!-- The iPad draws no bar and no rail, so this is its one way to Settings (#78). -->
          <a class="ic" href={resolve('/settings')} aria-label="Settings">
            <Settings />
          </a>
        {/if}
      {/if}
      <button
        class="add"
        class:round={phone}
        aria-label="Add something"
        onclick={() => sheet?.showModal()}
      >
        <Plus />
        {#if !phone}<span>Add something</span>{/if}
      </button>
    </header>

    {#if readingNotice}
      <p class="notice" role="status">Nothing is open yet. Pick something to start reading.</p>
    {/if}

    {#if !laptop && searching}
      <div class="search-bar">
        <Search />
        <input
          bind:this={search}
          bind:value={query}
          type="search"
          placeholder="Search"
          aria-label="Search your library"
          autocomplete="off"
        />
        <button class="clear" aria-label="Clear search" onclick={clearSearch}>
          <X />
        </button>
      </div>
    {/if}

    <nav class="chips" aria-label="Origin">
      {#each chips as chip (chip.id)}
        <button
          class="chip"
          class:on={origin === chip.id}
          class:no-icon={chip.id === 'all'}
          aria-pressed={origin === chip.id}
          onclick={() => (origin = chip.id)}
        >
          {#if chip.id !== 'all'}<OriginIcon origin={chip.origin} mine={chip.id === 'mine'} />{/if}
          {chip.label}
        </button>
      {/each}
    </nav>

    {#if actionError}
      <p class="note error" role="alert">{actionError}</p>
    {/if}

    {#if error}
      <div class="state">
        <span class="blank"><RefreshCw /></span>
        <h2>The library did not load</h2>
        <p>Your documents are safe. Try again in a moment.</p>
        <p class="detail">{error}</p>
        <button class="btn chalk" onclick={() => void load()}><RefreshCw />Try again</button>
      </div>
    {:else if !loaded}
      <div class="loading" role="status" aria-label="Looking for your documents">
        <div class="sk hero" aria-hidden="true"></div>
        <div class="grid sk-grid" aria-hidden="true">
          {#each [1, 2, 3, 4] as n (n)}
            <div>
              <div class="sk cv"></div>
              <div class="sk l1"></div>
              <div class="sk l2"></div>
            </div>
          {/each}
        </div>
      </div>
    {:else if docs.length === 0}
      <div class="state">
        <span class="blank"><Plus /></span>
        <h2>Nothing on your shelf yet</h2>
        <p>
          Paste text, give it a link or drop in an epub. It waits here until you want to hear it.
        </p>
        <button class="btn chalk" onclick={() => sheet?.showModal()}><Plus />Add something</button>
      </div>
    {:else if emptyOrigin}
      <div class="state">
        <span class="blank"><BookOpenText /></span>
        <h2>Nothing in {originLabel(originValue(origin))} yet</h2>
        <p>Pick another app or All to see what is on the shelf.</p>
        <button class="btn ghost" onclick={() => (origin = 'all')}>Show all</button>
      </div>
    {:else if noMatches}
      {#if query.trim() !== ''}
        <div class="state no-blank">
          <h2>Nothing matches "{query.trim()}"</h2>
          <p>Try another word, or look in a different app.</p>
          <button class="btn ghost" onclick={clearSearch}>Clear search</button>
        </div>
      {:else}
        <div class="state no-blank">
          <h2>Nothing matches that filter</h2>
          <p>Try another status, or show everything.</p>
          <button class="btn ghost" onclick={() => (status = 'all')}>Show everything</button>
        </div>
      {/if}
    {:else}
      {#if showResume && resume}
        <section class="hero" class:wide={!phone} style="--h: {heroHue}" aria-labelledby="continue">
          <Cover
            id={resume.id}
            title={resume.title}
            author={resume.author}
            origin={resume.origin}
            source={resume.source}
            size={phone ? 'lead' : 'wide'}
          />
          <div class="info">
            <p id="continue" class="lab">Continue</p>
            <h2>{resume.title}</h2>
            {#if phone}
              <p class="by">Chapter {resumeChapter}</p>
              <p class="where">{resumePercent}% read</p>
              <div class="foot">
                <div class="bar" aria-hidden="true">
                  <i style="width: {resumePercent}%"></i>
                </div>
                <a class="resume" href={resolve('/read/[id]', { id: resume.id })}>
                  <Play />Resume
                </a>
              </div>
            {:else}
              <p class="by">Chapter {resumeChapter}. {resumePercent}% read.</p>
              <div class="bar" aria-hidden="true">
                <i style="width: {resumePercent}%"></i>
              </div>
            {/if}
          </div>
          {#if phone}
            <button
              class="more"
              aria-label={`Actions for ${resume.title}`}
              onclick={() => void askDelete(resume)}
            >
              <Ellipsis />
            </button>
          {:else}
            <a class="resume" href={resolve('/read/[id]', { id: resume.id })}>
              <Play />Resume
            </a>
          {/if}
        </section>
      {/if}

      <div class="sh">
        <h2>{sectionTitle}</h2>
        <span class="count">{matched.length}</span>
        <label class="status">
          <select bind:value={status} aria-label="Status">
            {#each FILTERS as f (f.id)}
              <option value={f.id}>{f.label}</option>
            {/each}
          </select>
          <ChevronDown />
        </label>
      </div>

      {#if articleView}
        <div class="acards">
          {#each shown as doc (doc.id)}
            {@const job = jobOf(doc)}
            <article
              class="acard"
              class:on={laptop && doc.id === selected}
              style="--h: {originHue(doc.origin)}"
            >
              <a
                class="acard-body"
                href={resolve('/read/[id]', { id: doc.id })}
                onclick={(e) => {
                  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
                  e.preventDefault();
                  open(doc);
                }}
              >
                <p class="src"><OriginIcon origin={doc.origin} />{originLabel(doc.origin)}</p>
                <h3>{doc.title}</h3>
                <p class="meta" class:live={isLiveStatus(doc, job)}>{articleMeta(doc, job)}</p>
                {#if doc.progress}
                  <div class="bar" aria-hidden="true">
                    <i style="width: {Math.round(readFraction(doc) * 100)}%"></i>
                  </div>
                {/if}
              </a>
              <a
                class="play"
                href={resolve('/read/[id]', { id: doc.id })}
                aria-label={`Listen to ${doc.title}`}
              >
                <Play />
              </a>
            </article>
          {/each}
        </div>
      {:else if rowsView}
        <ul class="rows">
          {#each shown as doc (doc.id)}
            {@const job = jobOf(doc)}
            <li class="lrow" class:on={laptop && doc.id === selected}>
              <a
                href={resolve('/read/[id]', { id: doc.id })}
                onclick={(e) => {
                  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
                  e.preventDefault();
                  open(doc);
                }}
              >
                {#if isArticle(doc)}
                  <span class="tile" style="--h: {originHue(doc.origin)}">
                    <OriginIcon origin={doc.origin} />
                  </span>
                {:else}
                  <Cover
                    id={doc.id}
                    title={doc.title}
                    author={doc.author}
                    origin={doc.origin}
                    source={doc.source}
                    size="sm"
                  />
                {/if}
                <span class="t">
                  <span class="name">{doc.title}</span>
                  {#if isArticle(doc)}
                    <span class="src2" style="--h: {originHue(doc.origin)}">
                      {originLabel(doc.origin)} <span class="len">{lengthLabel(doc)}</span>
                    </span>
                  {:else}
                    <span class="cby">{byline(doc) || kindLabel(doc.source)}</span>
                  {/if}
                  <span class="meta" class:live={isLiveStatus(doc, job)}>
                    {shelfStatus(doc, job)}
                  </span>
                </span>
              </a>
            </li>
          {/each}
        </ul>
      {:else}
        <div class="grid">
          {#each shown as doc (doc.id)}
            {@const job = jobOf(doc)}
            {@const live = isLiveStatus(doc, job)}
            {#if laptop}
              <button class="card" class:on={doc.id === selected} onclick={() => open(doc)}>
                <Cover
                  id={doc.id}
                  title={doc.title}
                  author={doc.author}
                  origin={doc.origin}
                  source={doc.source}
                  size="fill"
                />
                <span class="cname">{doc.title}</span>
                {#if byline(doc)}<span class="cby">{byline(doc)}</span>{/if}
                <span class="cmeta" class:live>{shelfStatus(doc, job)}</span>
              </button>
            {:else}
              <a
                class="card"
                href={resolve('/read/[id]', { id: doc.id })}
                onclick={(e) => {
                  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
                  e.preventDefault();
                  open(doc);
                }}
              >
                <Cover
                  id={doc.id}
                  title={doc.title}
                  author={doc.author}
                  origin={doc.origin}
                  source={doc.source}
                  size="fill"
                />
                <span class="cname">{doc.title}</span>
                {#if byline(doc)}<span class="cby">{byline(doc)}</span>{/if}
                <span class="cmeta" class:live>{shelfStatus(doc, job)}</span>
              </a>
            {/if}
          {/each}
        </div>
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
<BookSheet
  bind:this={bookSheet}
  onnarrate={() => void refreshRecording()}
  ondelete={(doc) => void askDelete(doc)}
/>
<Confirm
  bind:this={confirm}
  title="Delete this document"
  body={confirmBody}
  confirmLabel="Delete"
  danger
  doc={pending}
  onconfirm={() => void doDelete()}
  onclose={() => (pending = null)}
/>

<style>
  main {
    max-width: 40rem;
    width: 100%;
    margin: 0 auto;
    padding: 1.25rem var(--gutter) 1.5rem;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1.25rem;
    align-content: start;
  }

  .shelf {
    min-width: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
    align-content: start;
  }

  /* ---- top row --------------------------------------------------------------------------------------- */

  .top {
    display: flex;
    /* min-height, not height: at 200% text the heading and the buttons no longer share one line and the row
       grows rather than letting the Add button slip behind the panel. */
    flex-wrap: wrap;
    align-items: center;
    gap: 0.375rem;
    min-height: 3.5rem;
  }

  h1 {
    flex: 1;
    margin: 0;
    font-family: var(--reading);
    font-size: 2rem;
    font-weight: 700;
    line-height: 1;
    letter-spacing: -0.01em;
  }

  .ic {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: var(--text-2);
    text-decoration: none;
  }

  .ic.fill {
    background: var(--raised);
    color: var(--chalk);
    box-shadow: inset 0 1px 0 var(--edge);
  }

  .ic :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .add {
    flex: none;
    min-height: 3rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    padding: 0 1.25rem;
    border: 0;
    border-radius: 999px;
    background: var(--chalk);
    color: var(--chalk-ink);
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .add.round {
    width: var(--target);
    min-height: var(--target);
    height: var(--target);
    padding: 0;
    background: var(--raised);
    color: var(--chalk);
    box-shadow: inset 0 1px 0 var(--edge);
  }

  .add :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .add.round :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
  }

  .search-field {
    width: 15.625rem;
    max-width: 100%;
    height: var(--target);
    display: flex;
    align-items: center;
    gap: 0.625rem;
    padding: 0 1rem;
    border-radius: 999px;
    background: var(--panel);
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--text-3);
    font-size: 0.875rem;
  }

  /* The input draws no outline of its own, so the field wears the ring the rest of the app shows (app.css). */
  .search-field:focus-within {
    outline: 2px solid var(--pill);
    outline-offset: 3px;
  }

  .search-field :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    flex: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .search-field input {
    flex: 1;
    min-width: 0;
    height: 100%;
    border: 0;
    outline: 0;
    background: transparent;
    color: var(--text);
    font-size: 0.875rem;
  }

  .search-field input::placeholder,
  .search-bar input::placeholder {
    color: var(--text-3);
  }

  input[type='search']::-webkit-search-cancel-button {
    display: none;
  }

  /* ---- notice, search row and chips ------------------------------------------------------------------ */

  .notice {
    margin: 0.625rem 0 0;
    padding: 0.6875rem 1rem;
    border-radius: 1rem;
    background: var(--panel);
    box-shadow: inset 0 1px 0 var(--edge);
    color: var(--text-2);
    font-size: 0.875rem;
    line-height: 1.5;
  }

  .search-bar {
    height: 3rem;
    display: flex;
    align-items: center;
    gap: 0.625rem;
    margin-top: 0.5rem;
    padding: 0 0.375rem 0 1rem;
    border-radius: 999px;
    background: var(--panel);
    box-shadow: inset 0 0 0 1px var(--line);
  }

  .search-bar :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    flex: none;
    fill: none;
    stroke: var(--text-3);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .search-bar input {
    flex: 1;
    min-width: 0;
    height: 100%;
    border: 0;
    outline: 0;
    background: transparent;
    color: var(--text);
    font-size: 1rem;
  }

  .clear {
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    flex: none;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: var(--text-2);
  }

  .clear :global(svg) {
    width: 1.25rem;
    height: 1.25rem;
    stroke: currentColor;
  }

  .chips {
    display: flex;
    gap: 0.5rem;
    margin: 0.5rem calc(-1 * var(--gutter)) 0;
    padding: 0.25rem var(--gutter);
    overflow-x: auto;
    scrollbar-width: none;
    mask-image: linear-gradient(90deg, #000 88%, transparent);
  }

  .chip {
    flex: none;
    height: var(--target);
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 1rem 0 0.8125rem;
    border: 0;
    border-radius: 999px;
    background: var(--panel);
    color: var(--text-2);
    box-shadow: inset 0 0 0 1px var(--line);
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 500;
  }

  .chip.no-icon {
    padding: 0 1rem;
  }

  .chip.on {
    background: var(--chalk);
    color: var(--chalk-ink);
    box-shadow: none;
  }

  .chip :global(svg) {
    width: 1.0625rem;
    height: 1.0625rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* ---- section header and status select -------------------------------------------------------------- */

  .sh {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.5rem;
    /* At 200% text the title, count and status filter no longer share one line, so the row grows instead of
       pushing the filter past the edge of the screen. */
    min-height: var(--target);
    margin: 1.375rem 0 0.375rem;
  }

  .sh h2 {
    margin: 0;
    font-family: var(--reading);
    font-size: 1.1875rem;
    font-weight: 700;
  }

  .count {
    color: var(--text-3);
    font-size: 0.875rem;
  }

  .status {
    position: relative;
    margin-left: auto;
    display: flex;
    align-items: center;
    height: var(--target);
    color: var(--text-2);
  }

  .status select {
    height: var(--target);
    padding: 0 1.5rem 0 0.75rem;
    border: 0;
    appearance: none;
    background: transparent;
    color: inherit;
    font-family: var(--ui);
    font-size: 0.875rem;
    font-weight: 500;
    cursor: pointer;
  }

  .status select option {
    background: var(--panel);
    color: var(--text);
  }

  .status :global(svg) {
    position: absolute;
    right: 0;
    width: 1.125rem;
    height: 1.125rem;
    pointer-events: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* ---- states ---------------------------------------------------------------------------------------- */

  .state {
    margin-top: 4rem;
    display: grid;
    justify-items: start;
    gap: 0.625rem;
  }

  .state.no-blank {
    margin-top: 2.75rem;
  }

  .blank {
    width: 4.75rem;
    height: 6.5rem;
    display: grid;
    place-items: center;
    margin-bottom: 0.75rem;
    border-radius: 0.875rem;
    background: var(--panel);
    box-shadow: inset 0 0 0 1.5px var(--line);
    color: var(--text-3);
  }

  .blank :global(svg) {
    width: 1.625rem;
    height: 1.625rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .state h2 {
    margin: 0;
    font-family: var(--reading);
    font-size: 1.6875rem;
    font-weight: 700;
    line-height: 1.12;
  }

  .state p {
    max-width: 30ch;
    margin: 0;
    color: var(--text-2);
    font-size: 0.9375rem;
    line-height: 1.5;
  }

  .state .detail {
    color: var(--text-3);
    font-size: 0.8125rem;
  }

  .btn {
    min-height: 3rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    margin-top: 0.625rem;
    padding: 0 1.25rem;
    border: 0;
    border-radius: 999px;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .btn :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .btn.chalk {
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .btn.ghost {
    background: transparent;
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--line);
  }

  .note {
    margin: 0.5rem 0 0;
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }

  /* ---- loading skeleton ------------------------------------------------------------------------------ */

  .loading {
    display: grid;
    gap: 0;
  }

  .sk {
    background: var(--panel);
  }

  .sk.hero {
    height: 11.125rem;
    margin-top: 1rem;
    border-radius: 1.75rem;
  }

  .sk.cv {
    aspect-ratio: 3 / 4;
    border-radius: 0.875rem;
  }

  .sk.l1 {
    width: 84%;
    height: 0.875rem;
    margin-top: 0.75rem;
    border-radius: 0.25rem;
  }

  .sk.l2 {
    width: 56%;
    height: 0.75rem;
    margin-top: 0.5rem;
    border-radius: 0.5rem;
  }

  .sk-grid {
    margin-top: 2rem;
  }

  /* ---- Continue -------------------------------------------------------------------------------------- */

  .hero {
    position: relative;
    display: flex;
    gap: 1rem;
    margin-top: 1rem;
    padding: 1.125rem;
    border-radius: 1.75rem;
    background: linear-gradient(158deg, oklch(0.43 0.115 var(--h)), oklch(0.26 0.075 var(--h)));
    color: oklch(0.97 0.015 var(--h));
    box-shadow:
      inset 0 1px 0 oklch(1 0 0 / 0.14),
      var(--shadow-hero);
  }

  .hero .info {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .lab {
    margin: 0.25rem 0 0.5625rem;
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 500;
    line-height: 1;
    opacity: 0.78;
  }

  .hero h2 {
    margin: 0 0 0.375rem;
    font-family: var(--reading);
    font-size: 1.5625rem;
    font-weight: 700;
    line-height: 1.1;
    overflow-wrap: anywhere;
  }

  .hero .by {
    margin: 0;
    font-size: 0.875rem;
    opacity: 0.82;
  }

  .hero .where {
    margin: 0;
    font-size: 0.8125rem;
    opacity: 0.65;
  }

  .hero .foot {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-top: auto;
    padding-top: 0.875rem;
  }

  .bar {
    flex: 1;
    height: 4px;
    border-radius: 999px;
    background: oklch(1 0 0 / 0.2);
    overflow: hidden;
  }

  .bar i {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: var(--pill);
  }

  .resume {
    flex: none;
    min-height: 3rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    padding: 0 1.25rem;
    border-radius: 999px;
    background: var(--pill);
    color: var(--pill-ink);
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
    text-decoration: none;
  }

  .resume :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    fill: currentColor;
    stroke: none;
  }

  .more {
    position: absolute;
    top: 0.5rem;
    right: 0.5rem;
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: inherit;
    opacity: 0.8;
  }

  .more :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: currentColor;
    stroke: currentColor;
  }

  /* ---- book grid ------------------------------------------------------------------------------------- */

  .grid {
    display: grid;
    /* Two across at the design size and one across at 200% text, where a 9 rem card no longer holds a
       two-line title inside its cover. The minimum is in rem so the cards grow with the text. */
    grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
    gap: 1.25rem 1rem;
  }

  .card {
    min-width: 0;
    display: grid;
    gap: 0;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text);
    text-align: left;
    text-decoration: none;
    font-family: var(--ui);
  }

  .cname {
    margin-top: 0.6875rem;
    font-family: var(--reading);
    font-size: 1rem;
    font-weight: 700;
    line-height: 1.2;
    overflow-wrap: anywhere;
  }

  .cby {
    margin-top: 0.125rem;
    font-size: 0.84375rem;
    color: var(--text-2);
    overflow-wrap: anywhere;
  }

  .cmeta {
    margin-top: 0.125rem;
    font-size: 0.8125rem;
    color: var(--text-3);
  }

  .live {
    color: var(--pill);
    font-weight: 500;
  }

  /* ---- article cards --------------------------------------------------------------------------------- */

  .acards {
    display: grid;
    gap: 0.75rem;
    margin-top: 0.75rem;
  }

  .acard {
    position: relative;
    border-radius: 1.375rem;
    background: oklch(0.235 0.05 var(--h));
    box-shadow: inset 0 1px 0 var(--edge);
  }

  .acard.on {
    outline: 2px solid var(--chalk);
    outline-offset: 3px;
  }

  .acard-body {
    display: grid;
    gap: 0.375rem;
    padding: 1rem 1rem 0.75rem 1.125rem;
    color: var(--text);
    text-decoration: none;
  }

  .acard .src {
    display: flex;
    align-items: center;
    gap: 0.4375rem;
    margin: 0;
    color: oklch(0.8 0.06 var(--h));
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 500;
  }

  .acard .src :global(svg) {
    width: 0.9375rem;
    height: 0.9375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .acard h3 {
    margin: 0;
    padding-right: 3.25rem;
    font-family: var(--reading);
    font-size: 1.3125rem;
    font-weight: 700;
    line-height: 1.15;
    overflow-wrap: anywhere;
  }

  .acard .meta {
    margin: 0;
    padding-right: 3rem;
    color: var(--text-3);
    font-size: 0.8125rem;
  }

  .acard .meta.live {
    color: var(--pill);
    font-weight: 500;
  }

  .acard .bar {
    margin-top: 0.5rem;
    margin-right: 3.5rem;
    background: oklch(1 0 0 / 0.14);
  }

  .acard .play {
    position: absolute;
    right: 0.625rem;
    bottom: 0.625rem;
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border-radius: 999px;
    background: oklch(1 0 0 / 0.1);
    color: var(--chalk);
  }

  .acard .play :global(svg) {
    width: 1.125rem;
    height: 1.125rem;
    fill: currentColor;
    stroke: none;
  }

  /* ---- mixed rows ------------------------------------------------------------------------------------ */

  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .lrow + .lrow {
    border-top: 1px solid var(--line);
  }

  .lrow a {
    display: flex;
    align-items: center;
    gap: 0.875rem;
    min-height: 5.625rem;
    padding: 0.5rem 0;
    color: var(--text);
    text-decoration: none;
  }

  .tile {
    flex: none;
    width: 3.25rem;
    height: 4.625rem;
    display: grid;
    place-items: center;
    border-radius: 0.625rem;
    background: oklch(0.3 0.07 var(--h));
    color: oklch(0.86 0.08 var(--h));
    box-shadow: inset 0 1px 0 oklch(1 0 0 / 0.14);
  }

  .tile :global(svg) {
    width: 1.375rem;
    height: 1.375rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .lrow .t {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.125rem;
  }

  .lrow .name {
    font-family: var(--reading);
    font-size: 1.0625rem;
    font-weight: 700;
    line-height: 1.2;
    overflow-wrap: anywhere;
  }

  .lrow .src2 {
    display: flex;
    align-items: center;
    gap: 0.4375rem;
    color: oklch(0.82 0.07 var(--h));
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 500;
  }

  .lrow .src2 .len {
    color: var(--text-3);
    font-weight: 400;
  }

  .lrow .meta {
    color: var(--text-3);
    font-size: 0.8125rem;
  }

  .lrow .meta.live {
    color: var(--pill);
    font-weight: 500;
  }

  .lrow.on .tile,
  .lrow.on :global(.cover) {
    outline: 2px solid var(--chalk);
    outline-offset: 3px;
  }

  /* ---- iPad ------------------------------------------------------------------------------------------ */

  main.ipad {
    max-width: none;
    padding: 1.875rem 2.5rem 2rem;
  }

  .ipad .top {
    min-height: 4rem;
  }

  .ipad h1 {
    font-size: 2.25rem;
  }

  .ipad .chips {
    margin: 0;
    padding: 0.25rem 0;
    mask-image: none;
  }

  .ipad .grid {
    grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
    gap: 1.625rem 1.125rem;
  }

  .ipad .sk-grid {
    grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
  }

  .ipad .sh {
    margin-top: 1.5rem;
  }

  /* ---- laptop ---------------------------------------------------------------------------------------- */

  main.laptop {
    max-width: none;
    padding: 0;
    gap: 0;
    /* The detail panel is physical chrome, like the rail: in px it keeps its 400 px at 200% text instead of
       doubling to 800 and crushing the shelf beside it. */
    grid-template-columns: minmax(0, 1fr) 400px;
    align-content: stretch;
  }

  .laptop .shelf {
    min-width: 0;
    padding: 1.875rem 2.25rem 4rem;
  }

  .laptop .top {
    gap: 0.875rem;
  }

  .laptop h1 {
    font-size: 2.25rem;
  }

  .laptop .chips {
    margin: 1.125rem 0 0;
    padding: 0.25rem 0;
    mask-image: none;
    overflow: visible;
  }

  .laptop .sh {
    margin-top: 1.25rem;
  }

  .laptop .grid {
    grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
    gap: 1.625rem 1.125rem;
  }

  .laptop .sk-grid {
    grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
  }

  .laptop .card.on :global(.cover) {
    outline: 2px solid var(--chalk);
    outline-offset: 3px;
  }

  .laptop .card {
    cursor: pointer;
  }

  .hero.wide {
    align-items: center;
    gap: 1.25rem;
    margin-top: 1.25rem;
    padding: 1rem 1.375rem 1rem 1rem;
  }

  .hero.wide .info {
    justify-content: center;
  }

  .hero.wide .lab {
    margin-top: 0;
  }

  .hero.wide h2 {
    margin-bottom: 0.25rem;
  }

  .hero.wide .bar {
    flex: none;
    max-width: 15rem;
    margin-top: 0.75rem;
  }

  .hero.wide .resume {
    margin-left: auto;
  }
</style>
