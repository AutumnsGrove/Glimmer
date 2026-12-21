<script lang="ts">
  import Play from '@lucide/svelte/icons/play';
  import X from '@lucide/svelte/icons/x';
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

  // A document's own sheet on a phone and an iPad (D62, board C6): the same content the laptop's detail
  // panel carries, washed in the book's tint. Tapping a cover, row or article card opens it instead of leaving
  // for the reader, and Delete names the document in the confirmation that follows.
  let {
    ondelete,
    onnarrate,
    onclose,
  }: {
    ondelete?: (doc: DocumentSummary) => void;
    onnarrate?: () => void;
    onclose?: () => void;
  } = $props();

  let dialog = $state<HTMLDialogElement>();
  let doc = $state<DocumentSummary | null>(null);
  let detail = $state<Doc | null>(null);
  let chapters = $state<Chapter[]>([]);
  let narration = $state<ChapterNarration[]>([]);
  let loading = $state(false);
  let loadError = $state('');
  let actionError = $state('');
  let narrating = $state(false);
  let started = $state('');
  let ask = $state<Confirm>();

  export function open(picked: DocumentSummary) {
    doc = picked;
    dialog?.showModal();
    void loadDoc(picked.id);
  }

  export function close() {
    dialog?.close();
  }

  /** Read the document's chapter list and narration again every time the sheet opens, so it is never stale. */
  async function loadDoc(id: string) {
    loading = true;
    loadError = '';
    actionError = '';
    started = '';
    detail = null;
    chapters = [];
    narration = [];
    try {
      const [d, n] = await Promise.all([api.getDocument(id), api.getNarration(id)]);
      if (doc?.id !== id) return;
      detail = d;
      chapters = d.chapters;
      narration = n.chapters;
    } catch (e) {
      if (doc?.id === id) loadError = messageOf(e);
    } finally {
      if (doc?.id === id) loading = false;
    }
  }

  const article = $derived(doc ? isArticle(doc) : false);
  const hue = $derived(
    doc
      ? article
        ? originHue(doc.origin)
        : tintHue(coverHue(doc.id), pillHue(appearance.effective.pill))
      : 0,
  );
  const voice = $derived(voiceInfo(detail?.voice || 'af_heart'));
  const current = $derived(doc?.progress?.chapter ?? -1);
  const resumeChapter = $derived((doc?.progress?.chapter ?? 0) + 1);
  const by = $derived(
    doc ? doc.author.trim() || (article ? originLabel(doc.origin) : kindLabel(doc.source)) : '',
  );
  const audioLine = $derived(
    !doc || doc.duration_ms === null || doc.narrated === 0
      ? ''
      : `${formatDuration(doc.duration_ms)} of audio${isNarrated(doc) ? '' : ' so far'}`,
  );
  const left = $derived(leftToRecord(narration));

  async function narrate(body: { chapter?: number }) {
    if (!doc || narrating) return;
    narrating = true;
    actionError = '';
    started = '';
    try {
      const { job } = await api.narrate(doc.id, { voice: detail?.voice || undefined, ...body });
      started =
        job.state === 'done' ? 'Already recorded, so nothing was asked for.' : 'Narration started.';
      onnarrate?.();
    } catch (e) {
      actionError = messageOf(e);
    } finally {
      narrating = false;
    }
  }

  function rest() {
    ask?.showModal();
  }

  function remove() {
    const picked = doc;
    dialog?.close();
    if (picked) ondelete?.(picked);
  }
</script>

<dialog bind:this={dialog} aria-labelledby="book-sheet-title" style="--h: {hue}" {onclose}>
  {#if doc}
    <div class="grip" aria-hidden="true"></div>
    <header class="head">
      <button class="close" aria-label="Close" onclick={() => dialog?.close()}>
        <X />
      </button>
      <div class="about">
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
          <h2 id="book-sheet-title">{doc.title}</h2>
          {#if by}<p class="by">{by}</p>{/if}
          {#if chapters.length > 0}
            <p class="m">{chapters.length} {chapters.length === 1 ? 'chapter' : 'chapters'}</p>
          {/if}
          {#if audioLine}<p class="m">{audioLine}</p>{/if}
        </div>
      </div>
    </header>

    <div class="body">
      {#if loading}
        <p class="note" role="status">Reading this document's chapters.</p>
      {:else if loadError}
        <p class="note error" role="alert">{loadError}</p>
      {:else if detail}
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
                <!-- A row opens the reader at that chapter; the route is resolved and the chapter is a query. -->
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
      {/if}
    </div>

    {#if detail && !loadError}
      <footer class="footer">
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
          <button class="danger" onclick={remove}>Delete</button>
        </div>
        <p class="fine">Recordings stay in the vault when you delete a document.</p>
      </footer>
    {/if}
  {/if}
</dialog>

<Confirm
  bind:this={ask}
  title="Narrate the rest?"
  body={`${left.chapters} ${left.chapters === 1 ? 'chapter' : 'chapters'} and ${left.sentences.toLocaleString('en-US')} ${left.sentences === 1 ? 'sentence' : 'sentences'} left, in ${voice.name}. It runs in the background and can take hours.`}
  confirmLabel="Narrate"
  onconfirm={() => void narrate({})}
/>

<style>
  dialog {
    width: 100%;
    max-width: none;
    max-height: calc(100dvh - 5.25rem);
    margin: auto auto 0;
    padding: 0;
    border: 0;
    border-radius: 2rem 2rem 0 0;
    background: linear-gradient(
      180deg,
      oklch(0.4 0.1 var(--h)) 0,
      oklch(0.28 0.075 var(--h)) 260px,
      oklch(0.22 0.04 var(--h)) 100%
    );
    color: oklch(0.97 0.015 var(--h));
    box-shadow:
      inset 0 1px 0 oklch(1 0 0 / 0.16),
      0 -30px 60px -20px oklch(0 0 0 / 0.7);
    overflow: hidden;
  }

  dialog[open] {
    display: flex;
    flex-direction: column;
  }

  dialog::backdrop {
    background: oklch(0 0 0 / 0.55);
  }

  .grip {
    flex: none;
    width: 2.5rem;
    height: 0.25rem;
    margin: 0.625rem auto 0.375rem;
    border-radius: 999px;
    background: currentColor;
    opacity: 0.4;
  }

  .head {
    position: relative;
    flex: none;
    padding: 0.5rem 1.25rem 0;
  }

  .close {
    position: absolute;
    top: 0.125rem;
    right: 0.75rem;
    width: var(--target);
    height: var(--target);
    display: grid;
    place-items: center;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: inherit;
    opacity: 0.85;
  }

  .close :global(svg) {
    width: 1.5rem;
    height: 1.5rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .about {
    display: flex;
    gap: 1.125rem;
    padding-right: 2.25rem;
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
    font-family: var(--ui);
    font-size: 0.9375rem;
    line-height: 1.35;
    opacity: 0.85;
  }

  .m {
    margin: 0;
    font-family: var(--ui);
    font-size: 0.8125rem;
    line-height: 1.45;
    opacity: 0.7;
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

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 1.125rem;
    margin-top: 1rem;
    padding: 0 1.25rem 0.5rem;
    overflow-y: auto;
  }

  .resume {
    min-height: 3rem;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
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
    color: inherit;
    font-family: var(--ui);
    font-size: 0.9375rem;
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

  .footer {
    flex: none;
    display: grid;
    gap: 0.625rem;
    padding: 0.75rem 1.25rem calc(1.25rem + env(safe-area-inset-bottom));
  }

  .footer button {
    min-height: 3rem;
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
    font-family: var(--ui);
    font-size: 0.78125rem;
    line-height: 1.5;
    opacity: 0.65;
  }

  .note {
    margin: 0;
    font-family: var(--ui);
    font-size: 0.875rem;
    opacity: 0.85;
  }

  .error {
    color: var(--danger);
  }

  @media (min-width: 40rem) {
    dialog {
      width: min(35rem, calc(100% - 2rem));
      max-height: 92dvh;
      margin: auto;
      padding: 1.625rem 1.75rem 1.5rem;
      border-radius: 2rem;
    }

    .grip {
      display: none;
    }

    .head {
      padding: 0;
    }

    .body {
      margin-top: 1.125rem;
      padding: 0;
    }

    .footer {
      padding: 1rem 0 0;
    }
  }
</style>
