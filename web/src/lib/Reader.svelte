<script lang="ts">
  import MessageSquare from '@lucide/svelte/icons/message-square';
  import { focus } from './focus.svelte.ts';
  import { currentChunk, isDimmed } from './focus.ts';
  import { annotations } from './annotations.svelte.ts';
  import { line, tint } from './markstyle.ts';
  import { byteInRun, rangeOf, runsFor, type Point } from './selection.ts';
  import { viewport } from './viewport.svelte.ts';
  import { around, paragraphChars, placeholderHeight, wordParagraphs } from './window.ts';
  import { onDestroy, untrack } from 'svelte';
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

  // Only the paragraphs near the screen and the playhead are drawn (#49). A chapter is thousands of sentences
  // and tens of thousands of word spans, which an iPhone cannot hold as live nodes, so the rest are an empty
  // box of the height they had, or a guess from their length before they were first drawn.
  const PIN = 2;
  const noObserver = typeof IntersectionObserver === 'undefined';
  let visible = $state.raw(new Set<number>());
  // Plain maps and sets on purpose: these are bookkeeping read at draw time, and a reactive one would redraw
  // every stand-in each time a height was noted.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const heights = new Map<number, number>();
  const measure = { height: 0, chars: 0 };

  // The paragraph the playhead is in, and the ones beside it, are always drawn: the follow scroll and the pill
  // need their spans whether or not the observer has reported them yet.
  const paraOf = $derived(wordParagraphs(player.paragraphs, player.words.length));
  const pinned = $derived(
    new Set(
      around(
        player.current >= 0 ? (paraOf[player.current] ?? 0) : 0,
        player.paragraphs.length,
        player.current >= 0 ? PIN : PIN + 2,
      ),
    ),
  );
  const shown = (p: number) => noObserver || visible.has(p) || pinned.has(p);

  const observer = noObserver
    ? null
    : new IntersectionObserver(
        (entries) => {
          // eslint-disable-next-line svelte/prefer-svelte-reactivity
          const next = new Set(visible);
          // Nothing is taken away from under a selection: drawing it again would drop the thumb's handles.
          const holding = !(window.getSelection()?.isCollapsed ?? true);
          for (const e of entries) {
            const el = e.target as HTMLElement;
            const p = Number(el.dataset.p);
            if (e.isIntersecting) next.add(p);
            else if (next.has(p) && !holding) {
              remember(p, el);
              next.delete(p);
            }
          }
          if (next.size !== visible.size || [...next].some((p) => !visible.has(p))) visible = next;
        },
        { rootMargin: '150% 0px' },
      );
  onDestroy(() => observer?.disconnect());

  function watch(node: HTMLElement) {
    observer?.observe(node);
    return { destroy: () => observer?.unobserve(node) };
  }

  /** Keeps how tall a paragraph was as drawn, so its box is the same height when it is not. */
  function remember(p: number, el: HTMLElement) {
    const h = el.offsetHeight;
    if (h <= 0) return;
    const chars = paragraphChars(player.paragraphs[p]!);
    const before = heights.get(p);
    heights.set(p, h);
    if (before === undefined) {
      measure.height += h;
      measure.chars += chars;
    }
  }

  function lineHeight(): number {
    // The first draw happens before the article is bound, so a stand-in is sized on a plain guess then.
    return (root && parseFloat(getComputedStyle(root).lineHeight)) || 28;
  }

  /** The box standing in for a paragraph that is not drawn. */
  function boxHeight(p: number): number {
    const perChar = measure.chars > 0 ? measure.height / measure.chars : 0;
    return placeholderHeight(
      heights.get(p),
      paragraphChars(player.paragraphs[p]!),
      perChar,
      lineHeight(),
    );
  }

  // A new chapter or a new width makes every remembered height wrong.
  $effect(() => {
    void player.doc?.id;
    void player.chapter;
    void viewport.layout;
    heights.clear();
    measure.height = 0;
    measure.chars = 0;
  });

  // Drawing a paragraph above the screen changes its height from the guess to the real one, which would push
  // the line being read down or up. Safari has no scroll anchoring, so the difference is put back by hand.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const stand = new Map<number, number>();
  $effect.pre(() => {
    void visible;
    void pinned;
    void player.paragraphs;
    stand.clear();
    if (!root) return;
    untrack(() => {
      for (let p = 0; p < root.children.length; p++) {
        const el = root.children[p] as HTMLElement;
        if (shown(p) && !el.firstElementChild) stand.set(p, el.offsetHeight);
      }
    });
  });
  $effect(() => {
    void visible;
    void pinned;
    void player.paragraphs;
    let shift = 0;
    for (const [p, was] of stand) {
      const el = root.children[p] as HTMLElement | undefined;
      if (!el) continue;
      if (el.getBoundingClientRect().top < 0) shift += el.offsetHeight - was;
    }
    stand.clear();
    if (Math.abs(shift) > 1) window.scrollBy({ top: shift });
  });

  // The current word is marked on the DOM directly rather than through a class on each of tens of thousands
  // of spans: one word changes per tick, so only two nodes should be touched.
  $effect(() => {
    // The paragraphs are replaced as the timeline grows or a mark moves a run, which discards the old spans
    // and their mark; a paragraph drawn newly has no mark either.
    void player.paragraphs;
    void annotations.list;
    void pinned;
    const i = player.current;
    marked?.classList.remove('cur');
    marked = i >= 0 ? root.querySelector<HTMLElement>(`[data-w="${i}"]`) : null;
    marked?.classList.add('cur');
    if (marked) follow(marked);
  });

  let settle: ReturnType<typeof setTimeout> | undefined;

  /**
   * Keeps the current line in the middle of the screen, and only when it drifts and nothing is selected.
   * A line that is screens away (a resume, a seek) is jumped to rather than scrolled to: the paragraphs on the
   * way are not drawn and their boxes are a guess, so a smooth scroll would end somewhere else. After a jump
   * the paragraphs near it are drawn and measured, so it looks again a few times and corrects.
   */
  function follow(el: HTMLElement, tries = 0) {
    clearTimeout(settle);
    if (performance.now() - lastUser < HOLD_MS) return;
    if (!window.getSelection()?.isCollapsed) return;
    const r = el.getBoundingClientRect();
    const h = window.innerHeight;
    if (r.top > h * 0.38 && r.bottom < h * 0.62) return;
    const by = r.top + r.height / 2 - h * 0.5;
    if (Math.abs(by) > h * 2) {
      window.scrollBy({ top: by, behavior: 'instant' });
      if (tries < 5) settle = setTimeout(() => marked && follow(marked, tries + 1), 150);
    } else {
      window.scrollBy({ top: by, behavior: 'smooth' });
    }
  }
  onDestroy(() => clearTimeout(settle));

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
    const { start, end } = rangeOf(a, b, edge);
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
  {#each player.paragraphs as para, p (p)}
    <div class="blk" data-p={p} use:watch style:height={shown(p) ? undefined : `${boxHeight(p)}px`}>
      {#if shown(p)}
        <p>
          {#each para.sentences as sentence, k (k)}
            {@const s = {
              chunk: sentence.chunk,
              runs: sentence.parts.flatMap((part) => runsFor(part, annotations.list)),
            }}
            <!-- Whitespace is text here: a stray space inside a word span would be drawn. Hence one line. -->
            <!-- prettier-ignore -->
            <span class="s" class:raw={s.chunk < 0} class:read={s.chunk >= 0 && s.chunk < nowChunk} class:now={s.chunk >= 0 && s.chunk === nowChunk} class:dim={focus.active && isDimmed(s.chunk, nowChunk)}>{#each s.runs as run, n (n)}{#if run.mark}<span class="marked" class:w={run.word !== undefined} data-w={run.word} data-o={run.o} data-e={run.e} data-id={run.mark.id} style="--mark: {line(run.mark.color)}; --tint: {tint(run.mark.color)}">{run.text}</span>{#if run.noteAtEnd}<span class="notes" role="img" aria-label="Has a note" style="--mark: {line(run.mark.color)}"><MessageSquare /></span>{/if}{:else if run.word !== undefined}<span class="w" data-w={run.word} data-o={run.o} data-e={run.e}>{run.text}</span>{:else}<span data-o={run.o} data-e={run.e}>{run.text}</span>{/if}{/each}</span>
          {/each}
        </p>
      {/if}
    </div>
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

  /* One per paragraph, drawn or not. flow-root keeps the paragraph's margin inside the box, so a stand-in
     measured from it is the same height as the paragraph it replaces. The scroll is corrected by hand (see
     the script), so the browser's own anchoring must not do it twice. */
  .blk {
    display: flow-root;
    overflow-anchor: none;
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

  .notes :global(svg) {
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
