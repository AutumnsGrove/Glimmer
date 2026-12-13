// A browser selection becomes a pair of byte offsets, and highlights become runs the reader can draw. Pure,
// so the awkward cases (an accent, a selection across two paragraphs, a selection across an existing mark) are
// tested without a browser.
//
// A run's `o` and `e` are its byte range in the document (layout.ts), and a word run also names the timeline
// word it is. A selection endpoint inside a word snaps to that word's edges, so a highlight is word-aligned in
// narrated text; outside a word the byte is exact, which is how un-narrated text keeps its precision.

import type { Annotation } from './api.ts';
import type { Part } from './layout.ts';
import { byteToIndex, indexToByte } from './timeline.ts';

/** A point in a rendered run: its byte start, its text, and how many UTF-16 units into it the caret is. */
export interface Point {
  o: number;
  text: string;
  offset: number;
}

export interface Range {
  start: number;
  end: number;
}

/** The byte offset of a point `offset` units into a run that starts at byte `o`. */
export function byteInRun(o: number, text: string, offset: number): number {
  const at = Math.max(0, Math.min(offset, text.length));
  return o + indexToByte(text)[at]!;
}

/**
 * Two endpoints, ordered so start is not after end. `snap` is how the reader turns a word endpoint into that
 * word's edge; without it the bytes are exact.
 */
export function rangeOf<T extends Point>(
  a: T,
  b: T,
  snap?: (p: T, side: 'start' | 'end') => number,
): Range {
  const x = snap ? snap(a, 'start') : byteInRun(a.o, a.text, a.offset);
  const y = snap ? snap(b, 'end') : byteInRun(b.o, b.text, b.offset);
  return x <= y ? { start: x, end: y } : { start: y, end: x };
}

/** A run the reader draws: the layout part, and the mark over it if there is one. */
export interface Run {
  text: string;
  o: number;
  e: number;
  word?: number;
  mark?: Annotation;
  /** True on the run that ends where a note-bearing mark does, so the glyph follows the mark once. */
  noteAtEnd: boolean;
}

/**
 * The mark covering a part, when several overlap: the one that starts latest wins, then the higher id, so a
 * newer highlight draws over an older one and the answer never depends on the order the service sent them.
 */
function topMark(marks: readonly Annotation[]): Annotation | undefined {
  let best: Annotation | undefined;
  for (const m of marks) {
    if (!best || m.start > best.start || (m.start === best.start && m.id > best.id)) best = m;
  }
  return best;
}

/**
 * The runs to draw for one layout part. A word part is never split, because its `data-w` is how the current
 * word is marked and how a tap seeks; a highlight over it is word-aligned by the selection itself. Any other
 * part is split at mark boundaries, so a mark inside un-narrated text draws exactly where it is.
 */
export function runsFor(part: Part, marks: readonly Annotation[]): Run[] {
  const hits = marks.filter((m) => m.start < part.e && part.o < m.end);
  if (part.word !== undefined || hits.length === 0) {
    const mark = topMark(hits);
    return [
      {
        text: part.text,
        o: part.o,
        e: part.e,
        word: part.word,
        mark,
        noteAtEnd: !!mark?.note && mark.end === part.e,
      },
    ];
  }

  const bounds = new Set<number>([part.o, part.e]);
  for (const m of hits) {
    if (m.start > part.o && m.start < part.e) bounds.add(m.start);
    if (m.end > part.o && m.end < part.e) bounds.add(m.end);
  }
  const edges = [...bounds].sort((a, b) => a - b);
  const toIndex = byteToIndex(part.text);
  const runs: Run[] = [];
  for (let i = 0; i < edges.length - 1; i++) {
    const a = edges[i]!;
    const b = edges[i + 1]!;
    const from = toIndex[a - part.o]!;
    const to = toIndex[b - part.o]!;
    if (to <= from) continue;
    const inside = hits.filter((m) => m.start <= a && b <= m.end);
    const mark = topMark(inside);
    runs.push({
      text: part.text.slice(from, to),
      o: a,
      e: b,
      mark,
      noteAtEnd: !!mark?.note && mark.end === b,
    });
  }
  return runs.length > 0 ? runs : [{ text: part.text, o: part.o, e: part.e, noteAtEnd: false }];
}
