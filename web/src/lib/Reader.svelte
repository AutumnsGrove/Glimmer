<script lang="ts">
  import { focus } from './focus.svelte.ts';
  import { currentChunk, isDimmed } from './focus.ts';
  import { annotations } from './annotations.svelte.ts';
  import { line, tint } from './markstyle.ts';
  import { byteInRun, runsFor, type Point } from './selection.ts';
  import { viewport } from './viewport.svelte.ts';
  import type { Player } from './player.svelte.ts';

  let {
    player,
    onselect,
    onmark,
  }: {
    player: Player;
    onselect?: (range: { start: number; end: number }, text: string, rect: DOMRect) => void;
    onmark?: (id: string, rect: DOMRect) => void;
  } = $props();

  let root: HTMLElement;
  let marked: HTMLElement | null = null;
  // When the listener last scrolled by hand. The pane follows the voice, but never fights a thumb, a selection,
  // or a menu.
  let lastUser = Number.NEGATIVE_INFINITY;
  const HOLD_MS = 4000;

  const nowChunk = $derived(currentChunk(player.words, player.current));

  // The paragraphs with their marks already laid over the runs. Rebuilt when the text grows or a highlight
  // changes, never on a playback tick: the current word is applied to the DOM directly below.
  const rendered = $derived.by(() =>
    player.paragraphs.map((para) => ({
      sentences: para.sentences.map((s) => ({
        chunk: s.chunk,
        runs: s.parts.flatMap((part) => runsFor(part, annotations.list)),
      })),
    })),
  );

  // The current word is marked on the DOM directly rather than through a class on each of tens of thousands
  // of spans: one word changes per tick, so only two nodes should be touched.
  $effect(() => {
    // The paragraphs are replaced as the timeline grows or a mark moves a run, which discards the old spans
    // and their mark.
    void rendered;
    const i = player.current;
    marked?.classList.remove('cur');
    marked = i >= 0 ? root.querySelector<HTMLElement>(`[data-w="${i}"]`) : null;
    marked?.classList.add('cur');
    if (marked) follow(marked);
  });

  /** Keeps the current line in the middle of the screen, and only when it drifts and nothing is selected. */
  function follow(el: HTMLElement) {
    if (performance.now() - lastUser < HOLD_MS) return;
    if (!window.getSelection()?.isCollapsed) return;
    const r = el.getBoundingClientRect();
    const h = window.innerHeight;
    if (r.top > h * 0.38 && r.bottom < h * 0.62) return;
    window.scrollBy({ top: r.top + r.height / 2 - h * 0.5, behavior: 'smooth' });
  }

  // A new width reflows the text under the same scroll offset, which moves the line being read. Put it back in
  // the middle in one jump: rotating an iPad is not a reason to animate, and nothing should be lost.
  $effect(() => {
    void viewport.layout;
    if (!marked) return;
    const r = marked.getBoundingClientRect();
    window.scrollTo({ top: window.scrollY + r.top + r.height / 2 - window.innerHeight * 0.5 });
  });

  function tap(e: MouseEvent) {
    // A drag that just made a selection is not a tap on a word.
    if (!window.getSelection()?.isCollapsed) return;
    const target = e.target as HTMLElement;
    const markedRun = target.closest<HTMLElement>('[data-id]');
    if (markedRun) {
      onmark?.(markedRun.dataset.id!, markedRun.getBoundingClientRect());
      return;
    }
    const word = target.closest<HTMLElement>('[data-w]');
    if (word) player.seekWord(Number(word.dataset.w));
  }

  /** The endpoint of a selection as a point in a rendered run, and the run it is in. */
  function pointAt(node: Node, offset: number): (Point & { el: HTMLElement | null }) | null {
    const element =
      node.nodeType === Node.TEXT_NODE ? node.parentElement : (node as Element | null);
    const run = element?.closest<HTMLElement>('[data-o]');
    if (!run) return null;
    const r = document.createRange();
    r.setStart(run, 0);
    r.setEnd(node, offset);
    return {
      o: Number(run.dataset.o),
      text: run.textContent ?? '',
      offset: r.toString().length,
      el: run,
    };
  }

  /** A selection endpoint's byte: a word run snaps to the word's edges, anything else is exact. */
  function edge(p: Point & { el: HTMLElement | null }, side: 'start' | 'end'): number {
    if (p.el?.dataset.w !== undefined) {
      return Number(side === 'start' ? p.el.dataset.o : p.el.dataset.e);
    }
    return byteInRun(p.o, p.text, p.offset);
  }

  let selectTimer: ReturnType<typeof setTimeout> | undefined;
  let lastRange = '';

  // `selectionchange` is the one event both a mouse and a touch selection reliably raise, but it fires while a
  // drag is still moving. The debounce settles it, and the byte range is compared so the menu is not reopened
  // for the same selection when the pointer lifts.
  function onSelectionChange() {
    clearTimeout(selectTimer);
    selectTimer = setTimeout(selected, 120);
  }

  /** The current selection as a byte range, or null when there is no real selection in the reader. */
  export function selectionRange(): {
    start: number;
    end: number;
    text: string;
    rect: DOMRect;
  } | null {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) return null;
    const range = sel.getRangeAt(0);
    if (!root.contains(range.commonAncestorContainer)) return null;
    const a = pointAt(range.startContainer, range.startOffset);
    const b = pointAt(range.endContainer, range.endOffset);
    if (!a || !b) return null;
    let start = edge(a, 'start');
    let end = edge(b, 'end');
    if (start > end) [start, end] = [end, start];
    if (end <= start) return null;
    const rects = range.getClientRects();
    const rect = rects.length > 0 ? rects[0]! : range.getBoundingClientRect();
    return { start, end, text: range.toString(), rect };
  }

  function selected() {
    const r = selectionRange();
    if (!r) return;
    const key = `${r.start}:${r.end}`;
    if (key === lastRange) return;
    lastRange = key;
    lastUser = performance.now();
    onselect?.({ start: r.start, end: r.end }, r.text, r.rect);
  }

  /** The page asks the reader to clear its idea of the last selection when a menu closes. */
  export function resetSelection() {
    lastRange = '';
  }

  function byHand() {
    lastUser = performance.now();
  }
</script>

<svelte:window onwheel={byHand} ontouchmove={byHand} />
<svelte:document onselectionchange={onSelectionChange} />

<!-- Keyboard users have the previous and next sentence keys and the seek bar, so the tap that jumps to a
     word is an extra for a pointer, not the only way in. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<article
  bind:this={root}
  class="reader"
  class:seekable={player.hasAudio}
  class:focus={focus.active}
  onclick={tap}
>
  {#each rendered as para, p (p)}
    <p>
      {#each para.sentences as s, k (k)}
        <!-- Whitespace is text here: a stray space inside a word span would be drawn. Hence one line. -->
        <!-- prettier-ignore -->
        <span class="s" class:raw={s.chunk < 0} class:read={s.chunk >= 0 && s.chunk < nowChunk} class:now={s.chunk >= 0 && s.chunk === nowChunk} class:dim={focus.active && isDimmed(s.chunk, nowChunk)}>{#each s.runs as run, n (n)}{#if run.mark}<span class="marked" class:w={run.word !== undefined} data-w={run.word} data-o={run.o} data-e={run.e} data-id={run.mark.id} style="--mark: {line(run.mark.color)}; --tint: {tint(run.mark.color)}">{run.text}</span>{#if run.noteAtEnd}<span class="notes" aria-label="Has a note" style="--mark: {line(run.mark.color)}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 5h14v10H11l-4 4v-4H5z" /></svg></span>{/if}{:else if run.word !== undefined}<span class="w" data-w={run.word} data-o={run.o} data-e={run.e}>{run.text}</span>{:else}<span data-o={run.o} data-e={run.e}>{run.text}</span>{/if}{/each}</span>
      {/each}
    </p>
  {/each}
</article>

<style>
  .reader {
    max-width: calc(var(--measure) + 2 * var(--gutter));
    margin: 0 auto;
    padding: 0 var(--gutter);
    font-family: var(--read-face, var(--reading));
    font-size: var(--text-size);
    line-height: var(--line-height);
  }

  p {
    margin: 0 0 1.4em;
    text-wrap: pretty;
  }

  .s {
    /* The tint wraps with the line instead of boxing the whole sentence */
    -webkit-box-decoration-break: clone;
    box-decoration-break: clone;
    border-radius: 0.3em;
    /* Only focus mode changes opacity. app.css turns every transition into 0.01ms under reduced motion,
       so the change is instant there without a rule here. */
    transition: opacity 180ms ease;
  }

  /* Focus mode keeps the current sentence and steps everything else back. Opacity on the span, so the
     line breaks, the centred position and the pill do not move. */
  .dim {
    opacity: 0.32;
  }

  .s.raw {
    color: var(--text-2);
  }

  .read {
    background: var(--read);
  }

  .now {
    background: var(--band);
  }

  .seekable .w {
    cursor: pointer;
  }

  /* A mark is a tint and a line, never the color alone, so it never looks like the read tint or the pill. */
  .marked {
    background: var(--tint);
    border-bottom: 2px solid var(--mark);
    border-radius: 0.25em 0.25em 0 0;
    -webkit-box-decoration-break: clone;
    box-decoration-break: clone;
    padding: 0.06em 0 0;
  }

  .notes {
    display: inline-flex;
    vertical-align: -0.15em;
    margin-left: 0.2em;
    color: var(--mark);
  }

  .notes svg {
    width: 0.8em;
    height: 0.8em;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  /* The pill is the only high-contrast thing on screen. A shadow, not padding, so it never reflows. It wins
     over a mark because a word can be both. */
  .w:global(.cur) {
    background: var(--pill);
    color: var(--pill-ink);
    border-radius: 0.3em;
    box-shadow: 0 0 0 0.14em var(--pill);
    border-bottom-color: transparent;
  }
</style>
