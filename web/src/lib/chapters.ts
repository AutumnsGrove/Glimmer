// How the contents list words a chapter. Pure, so Node tests it.

import type { Chapter, ChapterNarration, Job } from './api.ts';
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

/** How a running job names what it covers. A fresh job records a new take of one chapter (D56). */
export function jobCover(job: Pick<Job, 'chapter' | 'fresh'>): string {
  if (job.chapter === null) return job.fresh ? 'New take of the whole book' : 'The whole book';
  const which = `chapter ${job.chapter + 1}`;
  return job.fresh ? `New take of ${which}` : `Chapter ${job.chapter + 1}`;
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
  return wholeNumber(value);
}

/** A sentence a link names: its number in the document and a word in it (the first, when the link says none). */
export interface Place {
  chunk: number;
  word: number;
}

/**
 * The sentence a link names, when it names one: `?chunk=146` for the start of a sentence, `?chunk=146&word=2` for
 * a word in it. It is the coordinate a saved position and a bookmark already carry (D25), so a bookmark's own
 * link needs no conversion, and a highlight is named by the sentence its first word is in. A byte offset is
 * deliberately not accepted: it would be a second way to say the same thing.
 *
 * Junk is not a place: a chunk that is not a whole number from 0, or a word that is present and not one, names
 * nothing, and the book opens where she left off. A sentence the document does not have, or a word past the end
 * of its sentence, is caught where the words are known, not here.
 */
export function placeFrom(chunk: string | null, word: string | null): Place | null {
  const c = wholeNumber(chunk);
  if (c === null) return null;
  if (word === null || word.trim() === '') return { chunk: c, word: 0 };
  const w = wholeNumber(word);
  return w === null ? null : { chunk: c, word: w };
}

function wholeNumber(value: string | null): number | null {
  if (value === null || value.trim() === '') return null;
  const n = Number(value);
  return Number.isInteger(n) && n >= 0 ? n : null;
}

/**
 * The query the address bar should carry for where she is: the chapter on screen (null for a document with one,
 * which needs none) and the sentence the current word is in (null before a word is current). Null when the
 * address already says so, which is how a link's own `word` survives until she reads out of its sentence, and how
 * the address is left alone while a link is still landing. Only these two are ever written; nothing else the
 * page was opened with is kept, because the address is a statement of where she is and not a record of how she
 * got there.
 */
export function addressFor(
  chapter: number | null,
  chunk: number | null,
  now: Pick<URLSearchParams, 'get'>,
): string | null {
  const chapterOk = chapter === null || now.get('chapter') === String(chapter);
  const chunkOk = chunk === null || now.get('chunk') === String(chunk);
  if (chapterOk && chunkOk) return null;
  const query = new URLSearchParams();
  if (chapter !== null) query.set('chapter', String(chapter));
  if (chunk !== null) query.set('chunk', String(chunk));
  const text = query.toString();
  return text === '' ? '' : `?${text}`;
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
