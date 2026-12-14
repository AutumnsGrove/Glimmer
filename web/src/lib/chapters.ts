// How the contents list words a chapter. Pure, so Node tests it.

import type { Chapter, ChapterNarration } from './api.ts';
import { formatMoney } from './money.ts';

/** A chapter's own title, or "Chapter 3" when the source gave it none (a pasted text's one chapter is the
 *  document's title, and a split with no headings has blanks). */
export function chapterTitle(c: Pick<Chapter, 'idx' | 'title'>): string {
  const t = c.title.trim();
  return t || `Chapter ${c.idx + 1}`;
}

export type ChapterState = 'reading' | 'narrated' | 'part' | 'none';

export function chapterState(
  idx: number,
  current: number,
  n: ChapterNarration | undefined,
): ChapterState {
  if (idx === current) return 'reading';
  if (!n || n.chunks === 0 || n.narrated === 0) return 'none';
  return n.narrated >= n.chunks ? 'narrated' : 'part';
}

export const STATE_LABEL: Record<ChapterState, string> = {
  reading: 'Reading now',
  narrated: 'Narrated',
  part: 'Part narrated',
  none: 'Not narrated',
};

/** True when something is left to record, so "Narrate the rest" has something to do. */
export function hasUnnarrated(list: readonly ChapterNarration[]): boolean {
  return list.some((n) => n.chunks > 0 && n.narrated < n.chunks);
}

/**
 * What is left to record, for the confirm that comes before asking for it: the chapters with something missing,
 * and the sentences inside them. A whole book is hours of synthesis and possibly money, so the number she is
 * agreeing to is the number on the button's dialog rather than a guess.
 */
export function leftToRecord(list: readonly ChapterNarration[]): {
  chapters: number;
  sentences: number;
} {
  let chapters = 0;
  let sentences = 0;
  for (const n of list) {
    if (n.chunks <= 0 || n.narrated >= n.chunks) continue;
    chapters++;
    sentences += n.chunks - n.narrated;
  }
  return { chapters, sentences };
}

/**
 * What the whole book adds up to: how much audio exists, and what the paid fallback charged for it (D36). A
 * stopped job leaves both short of the book, which is the honest answer rather than a lie about the total.
 */
export function bookTotals(list: readonly ChapterNarration[]): {
  durationMs: number;
  spentMicroUSD: number;
} {
  let durationMs = 0;
  let spentMicroUSD = 0;
  for (const n of list) {
    durationMs += n.duration_ms;
    spentMicroUSD += n.spent_micro_usd;
  }
  return { durationMs, spentMicroUSD };
}

/** True when this one chapter has nothing left to record. */
export function chapterComplete(n: ChapterNarration | undefined): boolean {
  return !!n && n.chunks > 0 && n.narrated >= n.chunks;
}

/**
 * The chapter a link names, when it names one. A reader URL can carry `?chapter=3`, which is how a chapter row on
 * the shelf, a bookmark or a pasted link lands where it points. Junk is not a chapter and neither is a negative
 * index; an index past the end of the document is caught where the document is known, not here.
 */
export function chapterFrom(value: string | null): number | null {
  if (value === null || value.trim() === '') return null;
  const n = Number(value);
  return Number.isInteger(n) && n >= 0 ? n : null;
}

/** The chapter after this one, or null at the end of the book. */
export function nextChapter(count: number, idx: number): number | null {
  return idx + 1 < count ? idx + 1 : null;
}

/** What a chapter cost the provider, said only when it cost anything: "Paid $0.08", or ''. */
export function chapterCost(n: ChapterNarration | undefined): string {
  const money = n ? formatMoney(n.spent_micro_usd) : '';
  return money ? `Paid ${money}` : '';
}

/** The chapter a byte offset belongs to: the one holding it, else the last that begins at or before it. The
 *  paragraph break between two chapters is inside neither span, so it belongs to the chapter it follows. */
export function chapterAt(chapters: readonly Chapter[], offset: number): number {
  let found = -1;
  for (const c of chapters) {
    if (offset >= c.start && offset < c.end) return c.idx;
    if (c.start <= offset) found = c.idx;
  }
  return found;
}
