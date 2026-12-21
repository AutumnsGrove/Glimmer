<script lang="ts">
  import Play from '@lucide/svelte/icons/play';
  import { resolve } from '$app/paths';
  import { appearance } from '#lib/appearance.svelte.ts';
  import { pillHue } from '#lib/appearance.ts';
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
  import {
    coverHue,
    formatDuration,
    isArticle,
    isNarrated,
    kindLabel,
    originHue,
    originLabel,
    tintHue,
  } from '#lib/library.ts';
  import { voiceInfo } from '#lib/voices.ts';
  import Confirm from './Confirm.svelte';
  import Cover from './Cover.svelte';
  import OriginIcon from './OriginIcon.svelte';

  // The laptop's detail panel (D62, mockup C3): washed in the selected book's tint, with what it is, how far
  // it is recorded and read, and the things the shelf does to it. It reads the selected document's chapter list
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
  const current = $derived(doc.progress?.chapter ?? -1);
  const resumeChapter = $derived((doc.progress?.chapter ?? 0) + 1);
  const article = $derived(isArticle(doc));
  const hue = $derived(
    article ? originHue(doc.origin) : tintHue(coverHue(doc.id), pillHue(appearance.effective.pill)),
  );
  const by = $derived(
    doc.author.trim() || (article ? originLabel(doc.origin) : kindLabel(doc.source)),
  );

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

<aside class="panel" style="--h: {hue}" aria-label="Selected document">
  {#if loading}
    <p class="note" role="status">Reading this document's chapters.</p>
  {:else if loadError}
    <p class="note error" role="alert">{loadError}</p>
  {:else if detail}
    <div class="head">
      {#if article}
        <span class="tile" style="--h: {originHue(doc.origin)}" aria-hidden="true">
          <OriginIcon origin={doc.origin} />
        </span>
      {:else}
        <Cover
          id={doc.id}
          title={doc.title}
          author={doc.author}
          origin={doc.origin}
          source={doc.source}
          size="xl"
        />
      {/if}
      <div class="who">
        <h2>{doc.title}</h2>
        <p class="by">{by}</p>
        <p class="m">{chapters.length} {chapters.length === 1 ? 'chapter' : 'chapters'}</p>
        {#if audioLine}<p class="m">{audioLine}</p>{/if}
      </div>
    </div>

    <a class="resume" href={resolve('/read/[id]', { id: doc.id })}>
      <Play />
      {doc.progress ? `Resume at chapter ${resumeChapter}` : 'Start reading'}
    </a>

    <section class="toc">
      <h3>Chapters</h3>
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
      {#if actionError}
        <p class="note error" role="alert">{actionError}</p>
      {:else if started}
        <p class="note" role="status">{started}</p>
      {/if}
      <div class="row">
        <button
          class="ghost"
          disabled={narrating}
          onclick={() => void narrate({ chapter: current >= 0 ? current : 0 })}
        >
          Re-narrate
        </button>
        <button class="danger" onclick={ondelete}>Delete</button>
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
    gap: 1.125rem;
    padding: 2rem 1.75rem 1.5rem;
    background: linear-gradient(
      180deg,
      oklch(0.36 0.1 var(--h)) 0,
      oklch(0.25 0.06 var(--h)) 300px,
      oklch(0.2 0.035 var(--h)) 100%
    );
    box-shadow: inset 1px 0 0 oklch(1 0 0 / 0.08);
    overflow-y: auto;
  }

  .head {
    display: flex;
    gap: 1.125rem;
  }

  .tile {
    flex: none;
    width: 7.25rem;
    height: 10.25rem;
    display: grid;
    place-items: center;
    border-radius: 0.75rem;
    background: oklch(0.3 0.07 var(--h));
    color: oklch(0.86 0.08 var(--h));
    box-shadow:
      inset 0 1px 0 oklch(1 0 0 / 0.14),
      var(--shadow-cover);
  }

  .tile :global(svg) {
    width: 2.75rem;
    height: 2.75rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.75;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .who {
    min-width: 0;
    padding-top: 0.125rem;
  }

  h2 {
    margin: 0 0 0.375rem;
    font-family: var(--reading);
    font-size: 1.6875rem;
    font-weight: 700;
    line-height: 1.1;
    overflow-wrap: anywhere;
  }

  .by {
    margin: 0 0 0.125rem;
    font-size: 0.9375rem;
    line-height: 1.35;
    opacity: 0.85;
  }

  .m {
    margin: 0;
    font-size: 0.8125rem;
    line-height: 1.45;
    opacity: 0.7;
  }

  .resume {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    min-height: 3rem;
    margin-top: 0.375rem;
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
  }

  .toc {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    margin-top: 0.375rem;
  }

  .toc h3 {
    margin: 0 0 0.125rem;
    font-family: var(--ui);
    font-size: 0.8125rem;
    font-weight: 500;
    opacity: 0.7;
  }

  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  li {
    border-top: 1px solid oklch(1 0 0 / 0.12);
  }

  li a {
    display: grid;
    grid-template-columns: 1.375rem 1fr auto;
    align-items: center;
    gap: 0.5rem;
    min-height: 2.875rem;
    padding: 0 0.25rem;
    border-radius: 0.5rem;
    font-size: 0.9375rem;
    color: inherit;
    text-decoration: none;
  }

  .num {
    opacity: 0.6;
    font-size: 0.875rem;
    font-variant-numeric: tabular-nums;
  }

  .state {
    font-size: 0.8125rem;
    opacity: 0.65;
  }

  li[data-state='reading'] .state {
    color: var(--pill);
    opacity: 1;
    font-weight: 500;
  }

  .actions {
    display: grid;
    gap: 0.625rem;
    padding-top: 0.5rem;
  }

  .actions button {
    min-height: 3rem;
    padding: 0 1rem;
    border: 0;
    border-radius: 999px;
    font-family: var(--ui);
    font-size: 0.9375rem;
    font-weight: 600;
  }

  .rest {
    width: 100%;
    background: var(--chalk);
    color: var(--chalk-ink);
  }

  .row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.625rem;
  }

  .ghost {
    background: transparent;
    color: var(--text);
    box-shadow: inset 0 0 0 1px var(--line);
  }

  .danger {
    background: transparent;
    color: var(--danger);
    box-shadow: inset 0 0 0 1px oklch(0.77 0.13 25 / 0.4);
  }

  button:disabled {
    opacity: 0.5;
  }

  .fine {
    margin: 0;
    font-size: 0.78125rem;
    line-height: 1.5;
    opacity: 0.65;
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
