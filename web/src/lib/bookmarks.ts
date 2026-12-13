// What the marks list decides, kept out of the components so Node tests it. Today a mark is a bookmark; a
// highlight or a highlight with a note arrives as another kind, not as a second list.
//
// A bookmark is a sentence and a word within it, the same coordinate space a reading position uses (D37),
// so nothing here converts between spaces.

import type { Bookmark, Chapter } from './api.ts';
import { chapterTitle } from './chapters.ts';
import { firstWordOfChunk, wordAtPosition, START_MS, type Word } from './timeline.ts';

export type MarkKind = 'bookmark';

export interface Mark {
  id: string;
  kind: MarkKind;
  chapter: number;
  chunk: number;
  word: number;
  /** The sentence, as the service sent it. */
  excerpt: string;
  /** "Bookmark" today; "Rose · note" once highlights carry a color and a note. */
  label: string;
  /** A note on the mark, empty for a bookmark. */
  note: string;
  /** Where it is in its chapter's audio, or '' when that chapter's timings are not loaded. */
  clock: string;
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
 * Rows grouped by chapter, in chapter and then document order, each labelled. `timings` is the timeline of
 * every chapter that has one loaded; a mark whose chapter is not there keeps its sentence and loses only its
 * clock, rather than the list inventing a time.
 */
export function markGroups(
  bookmarks: readonly Bookmark[],
  chapters: readonly Chapter[],
  timings: ReadonlyMap<number, readonly Word[]>,
): MarkGroup[] {
  const sorted = [...bookmarks].sort(
    (a, b) =>
      a.chapter - b.chapter ||
      a.chunk - b.chunk ||
      a.word - b.word ||
      a.created_at.localeCompare(b.created_at) ||
      a.id.localeCompare(b.id),
  );

  const byChapter = new Map<number, Mark[]>();
  for (const b of sorted) {
    const words = timings.get(b.chapter);
    let clock = '';
    if (words && words.length > 0) {
      const at = wordAtPosition(words, b.chunk, b.word);
      const i = at >= 0 ? at : firstWordOfChunk(words, b.chunk);
      if (i >= 0) clock = formatClock(words[i]![START_MS]);
    }
    const mark: Mark = {
      id: b.id,
      kind: 'bookmark',
      chapter: b.chapter,
      chunk: b.chunk,
      word: b.word,
      excerpt: b.text,
      label: 'Bookmark',
      note: b.note,
      clock,
    };
    const rows = byChapter.get(b.chapter);
    if (rows) rows.push(mark);
    else byChapter.set(b.chapter, [mark]);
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
