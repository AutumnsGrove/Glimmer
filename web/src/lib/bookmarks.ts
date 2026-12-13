// What the marks list decides, kept out of the components so Node tests it. A mark is a bookmark, a highlight,
// or a highlight with a note; the list is one list with a kind on each row, not three lists.
//
// A bookmark is a sentence and a word within it, the same coordinate space a reading position uses (D37). A
// highlight is a byte range (D38). Both are converted to a byte position for ordering, so the two kinds
// interleave where they are in the text.

import type { Annotation, Bookmark, Chapter, MarkColor } from './api.ts';
import { MARK_NAME } from './markstyle.ts';
import { chapterAt, chapterTitle } from './chapters.ts';
import {
  firstWordOfChunk,
  wordAtOffset,
  wordAtPosition,
  START,
  START_MS,
  type Word,
} from './timeline.ts';

export type MarkKind = 'bookmark' | 'highlight' | 'note';

export interface Mark {
  id: string;
  kind: MarkKind;
  chapter: number;
  /** Byte position, for ordering and seeking. A bookmark uses its sentence's first word when the chapter's
   *  timings are loaded, else the sentence number as a proxy. */
  start: number;
  end?: number;
  chunk?: number;
  word?: number;
  /** The sentence or the quote, as the service sent it. */
  excerpt: string;
  label: string;
  note: string;
  /** Where it is in its chapter's audio, or '' when that chapter's timings are not loaded. */
  clock: string;
  color?: MarkColor;
}

export interface MarkGroup {
  chapter: number;
  title: string;
  marks: Mark[];
}

/** m:ss, or h:mm:ss past an hour. A chapter is minutes, but the longer form keeps a long one from reading 90:00. */
export function formatClock(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '';
  const total = Math.round(ms / 1000);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = String(total % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`;
}

/** The bookmark already on a sentence, if there is one. The toggle keeps at most one; a row is shown for each. */
export function onSentence(bookmarks: readonly Bookmark[], chunk: number): Bookmark | undefined {
  return bookmarks.find((b) => b.chunk === chunk);
}

/** What a write that failed was trying to do. */
export type FailedWrite = { kind: 'add'; chunk: number } | { kind: 'remove'; id: string };

/**
 * Whether a fresh read already shows what a failed write was after. If it does, the write landed and only its
 * answer was lost, so the message is stale rather than a write that did not happen.
 */
export function writeSettled(failed: FailedWrite, bookmarks: readonly Bookmark[]): boolean {
  return failed.kind === 'add'
    ? bookmarks.some((b) => b.chunk === failed.chunk)
    : !bookmarks.some((b) => b.id === failed.id);
}

export interface Place {
  chunk: number;
  /** The word's index inside its sentence, which is what `progress` and a bookmark both store. */
  word: number;
}

/** The place a timeline word names, or null before the first word (a document with no audio yet). */
export function placeOf(word: Word | undefined): Place | null {
  return word ? { chunk: word[4], word: word[5] } : null;
}

/**
 * Rows grouped by chapter, in chapter and then text order, each labelled. `timings` is the timeline of every
 * chapter that has one loaded; a mark whose chapter is not there keeps its words and loses only its clock,
 * rather than the list inventing a time.
 */
export function markGroups(
  bookmarks: readonly Bookmark[],
  annotations: readonly Annotation[],
  chapters: readonly Chapter[],
  timings: ReadonlyMap<number, readonly Word[]>,
): MarkGroup[] {
  const rows: Mark[] = [];

  for (const b of bookmarks) {
    const words = timings.get(b.chapter);
    let clock = '';
    let start = b.chunk;
    if (words && words.length > 0) {
      const at = wordAtPosition(words, b.chunk, b.word);
      const i = at >= 0 ? at : firstWordOfChunk(words, b.chunk);
      if (i >= 0) {
        clock = formatClock(words[i]![START_MS]);
        start = words[i]![START];
      }
    }
    rows.push({
      id: b.id,
      kind: 'bookmark',
      chapter: b.chapter,
      start,
      chunk: b.chunk,
      word: b.word,
      excerpt: b.text,
      label: 'Bookmark',
      note: b.note,
      clock,
    });
  }

  for (const a of annotations) {
    const at = chapterAt(chapters, a.start);
    const chapter = at >= 0 ? at : (chapters[0]?.idx ?? -1);
    const words = timings.get(chapter);
    let clock = '';
    if (words && words.length > 0) {
      const i = wordAtOffset(words, a.start);
      if (i >= 0) clock = formatClock(words[i]![START_MS]);
    }
    rows.push({
      id: a.id,
      kind: a.note ? 'note' : 'highlight',
      chapter,
      start: a.start,
      end: a.end,
      excerpt: a.quote,
      label: `${MARK_NAME[a.color]}${a.note ? ' · note' : ''}`,
      note: a.note,
      clock,
      color: a.color,
    });
  }

  rows.sort(
    (x, y) =>
      x.chapter - y.chapter ||
      x.start - y.start ||
      (x.chunk ?? 0) - (y.chunk ?? 0) ||
      (x.word ?? 0) - (y.word ?? 0) ||
      x.id.localeCompare(y.id),
  );

  const byChapter = new Map<number, Mark[]>();
  for (const mark of rows) {
    const list = byChapter.get(mark.chapter);
    if (list) list.push(mark);
    else byChapter.set(mark.chapter, [mark]);
  }

  return chapters
    .filter((c) => byChapter.has(c.idx))
    .map((c) => ({ chapter: c.idx, title: chapterHeading(c), marks: byChapter.get(c.idx)! }));
}

/** "Chapter 1 · Loomings", or just "Chapter 3" when the source gave the chapter no title of its own. */
export function chapterHeading(c: Chapter): string {
  const n = `Chapter ${c.idx + 1}`;
  const title = chapterTitle(c);
  return title === n ? n : `${n} · ${title}`;
}
