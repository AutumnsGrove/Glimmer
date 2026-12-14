<script lang="ts">
  import { resolve } from '$app/paths';
  import {
    api,
    messageOf,
    type Chapter,
    type ChapterNarration,
    type Doc,
    type DocumentSummary,
  } from '#lib/api.ts';
  import {
    chapterState,
    chapterTitle,
    hasUnnarrated,
    leftToRecord,
    STATE_LABEL,
  } from '#lib/chapters.ts';
  import { kindLabel, formatDuration, isNarrated, readFraction } from '#lib/library.ts';
  import { voiceInfo } from '#lib/voices.ts';
  import Confirm from './Confirm.svelte';
  import Cover from './Cover.svelte';

  // The laptop's detail panel (mockups/LibraryLaptop.dc.html): what the selected document is, how far it is
  // recorded and read, and the two things the shelf does to it. It reads the selected document's chapter list
  // and narration, never every row's.
  let {
    doc,
    ondelete,
    onnarrate,
  }: {
    doc: DocumentSummary;
    ondelete: () => void;
    /** A job was asked for from here, so the shelf can ask what is recording now rather than at its next tick. */
    onnarrate: () => void;
  } = $props();

  let detail = $state<Doc | null>(null);
  let chapters = $state<Chapter[]>([]);
  let narration = $state<ChapterNarration[]>([]);
  let loading = $state(false);
  let loadError = $state('');
  let actionError = $state('');
  let narrating = $state(false);
  let started = $state('');
  let ask = $state<Confirm>();

  $effect(() => {
    const id = doc.id;
    loading = true;
    loadError = '';
    actionError = '';
    started = '';
    detail = null;
    chapters = [];
    narration = [];
    void (async () => {
      try {
        const [d, n] = await Promise.all([api.getDocument(id), api.getNarration(id)]);
        if (doc.id !== id) return;
        detail = d;
        chapters = d.chapters;
        narration = n.chapters;
      } catch (e) {
        if (doc.id === id) loadError = messageOf(e);
      } finally {
        if (doc.id === id) loading = false;
      }
    })();
  });

  const voice = $derived(voiceInfo(detail?.voice || 'af_heart'));
  const percent = $derived(Math.round(readFraction(doc) * 100));
  const current = $derived(doc.progress?.chapter ?? -1);
  const resumeChapter = $derived((doc.progress?.chapter ?? 0) + 1);

  // The audio length the service actually knows. A book nobody has recorded has none, so the line is left out
  // rather than invented; a partial recording says how much exists so far.
  const audioLine = $derived(
    doc.duration_ms === null || doc.narrated === 0
      ? ''
      : `${formatDuration(doc.duration_ms)} of audio${isNarrated(doc) ? '' : ' so far'}`,
  );

  async function narrate(body: { chapter?: number }) {
    if (narrating) return;
    narrating = true;
    actionError = '';
    started = '';
    try {
      const { job } = await api.narrate(doc.id, { voice: detail?.voice || undefined, ...body });
      started =
        job.state === 'done' ? 'Already recorded, so nothing was asked for.' : 'Narration started.';
      onnarrate();
    } catch (e) {
      actionError = messageOf(e);
    } finally {
      narrating = false;
    }
  }

  const left = $derived(leftToRecord(narration));

  /**
   * The rest of a book is hours of synthesis and possibly money, so the shelf asks first, in the same numbers the
   * reader's contents list uses. A chapter is one chapter, and stays a single tap.
   */
  function rest() {
    ask?.showModal();
  }
</script>

<aside class="panel" aria-label="Selected document">
  {#if loading}
    <p class="note" role="status">Reading this document's chapters.</p>
  {:else if loadError}
    <p class="note error" role="alert">{loadError}</p>
  {:else if detail}
    <div class="head">
      <Cover id={doc.id} title={doc.title} />
      <div class="who">
        <h2>{doc.title}</h2>
        <p class="meta">{kindLabel(doc.source)}</p>
        <p class="meta">{chapters.length} {chapters.length === 1 ? 'chapter' : 'chapters'}</p>
        {#if audioLine}<p class="meta">{audioLine}</p>{/if}
        {#if doc.progress}<p class="meta">{percent}% read</p>{/if}
      </div>
    </div>

    <a class="resume" href={resolve('/read/[id]', { id: doc.id })}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 5v14l11-7z" /></svg>
      {doc.progress ? `Resume at chapter ${resumeChapter}` : 'Start reading'}
    </a>

    <section class="chapters">
      <p class="label">Chapters</p>
      <ol>
        {#each chapters as c (c.idx)}
          {@const state = chapterState(c.idx, current, narration[c.idx])}
          <li data-state={state}>
            <!-- A row opens the reader at that chapter, which is what `?chapter=` is for. A link rather than a
                 button: it is a place, so the middle click, the copy and the keyboard all work for free. The route
                 is resolved; the chapter is a query the route cannot carry. -->
            <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
            <a href={`${resolve('/read/[id]', { id: doc.id })}?chapter=${c.idx}`}>
              <span class="num">{c.idx + 1}</span>
              <span class="title">{chapterTitle(c)}</span>
              <span class="state">{STATE_LABEL[state]}</span>
            </a>
          </li>
        {/each}
      </ol>
    </section>

    <div class="actions">
      {#if hasUnnarrated(narration)}
        <button class="rest" disabled={narrating} onclick={rest}>
          Narrate the rest in {voice.name}
        </button>
      {/if}
      <p class="fine">
        Audio is content-addressed, so anything already recorded is reused and Re-narrate finishes
        at once.
      </p>
      {#if actionError}
        <p class="note error" role="alert">{actionError}</p>
      {:else if started}
        <p class="note" role="status">{started}</p>
      {/if}
      <div class="row">
        <button
          class="quiet"
          disabled={narrating}
          onclick={() => void narrate({ chapter: current >= 0 ? current : 0 })}
        >
          Re-narrate
        </button>
        <button class="danger" onclick={ondelete}>Delete…</button>
      </div>
      <p class="fine">Recordings stay in the vault when you delete a document.</p>
    </div>
  {/if}
</aside>

<Confirm
  bind:this={ask}
  title="Narrate the rest?"
  body={`${left.chapters} ${left.chapters === 1 ? 'chapter' : 'chapters'} and ${left.sentences.toLocaleString('en-US')} ${left.sentences === 1 ? 'sentence' : 'sentences'} left, in ${voice.name}. It runs in the background and can take hours.`}
  confirmLabel="Narrate"
  onconfirm={() => void narrate({})}
/>

<style>
  .panel {
    position: sticky;
    top: 0;
    height: 100dvh;
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    padding: 1.5rem 1.25rem;
    background: var(--panel);
    border-left: 1px solid var(--line);
    overflow-y: auto;
  }

  .head {
    display: flex;
    gap: 1rem;
  }

  .who {
    min-width: 0;
  }

  h2 {
    margin: 0 0 0.25rem;
    font-family: var(--reading);
    font-size: 1.25rem;
    font-weight: 700;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }

  .meta {
    margin: 0;
    font-size: 0.8125rem;
    line-height: 1.4;
    color: var(--text-2);
  }

  .resume {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    min-height: 3.25rem;
    border-radius: 999px;
    background: var(--pill);
    color: var(--pill-ink);
    font-weight: 600;
    text-decoration: none;
  }

  .resume svg {
    width: 1rem;
    height: 1rem;
    fill: currentColor;
  }

  .chapters {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .label {
    margin: 0 0 0.375rem;
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--text-2);
  }

  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  li {
    border-top: 1px solid var(--line);
  }

  li a {
    display: grid;
    grid-template-columns: 1.5rem 1fr auto;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--target);
    padding: 0 0.25rem;
    border-radius: 0.5rem;
    font-size: 0.875rem;
    color: inherit;
    text-decoration: none;
  }

  li a:hover {
    background: var(--raised);
  }

  .num {
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
  }

  .state {
    font-size: 0.75rem;
    color: var(--text-2);
  }

  li[data-state='reading'] .state {
    color: var(--pill);
    font-weight: 600;
  }

  .actions {
    display: grid;
    gap: 0.5rem;
    padding-top: 1rem;
    border-top: 1px solid var(--line);
  }

  .actions button {
    min-height: 3rem;
    padding: 0 1rem;
    border-radius: 999px;
    font-family: var(--ui);
    font-weight: 600;
  }

  .rest {
    border: 0;
    background: var(--pill);
    color: var(--pill-ink);
  }

  .quiet {
    border: 1px solid var(--line);
    background: transparent;
    color: var(--text);
  }

  .danger {
    border: 1px solid var(--danger);
    background: transparent;
    color: var(--danger);
  }

  .row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.5rem;
  }

  .fine {
    margin: 0;
    font-size: 0.75rem;
    line-height: 1.4;
    color: var(--text-2);
  }

  .note {
    margin: 0;
    font-size: 0.875rem;
    color: var(--text-2);
  }

  .error {
    color: var(--danger);
  }
</style>
