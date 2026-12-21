// What the library screen decides, kept out of the components so Node can test it. The service reports
// counts (docs/API.md); the words "finished", "narrated" and "reading" are defined here, once.

import type { DocumentSummary, Job, WouldRemove } from './api.ts';
import { formatMoney } from './money.ts';

export type Filter = 'all' | 'reading' | 'finished' | 'narrated' | 'not-narrated';

export const FILTERS: readonly { id: Filter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'reading', label: 'Reading' },
  { id: 'finished', label: 'Finished' },
  { id: 'narrated', label: 'Narrated' },
  { id: 'not-narrated', label: 'Not narrated' },
];

/** The origin filter: everything, the documents added here, or one app's own view (D62). */
export type OriginFilter = 'all' | 'mine' | `app:${string}`;

export interface OriginChip {
  id: OriginFilter;
  origin: string;
  label: string;
}

/** The apps the shelves have a glyph and a tint for; any other origin gets a neutral one. A Map, not a plain
 *  object, so an origin named like a prototype key ("constructor", "toString") is just an unknown app. */
export const ORIGINS = new Map<string, { label: string; hue: number }>([
  ['harbor', { label: 'Harbor', hue: 225 }],
  ['ink', { label: 'Ink', hue: 335 }],
  ['polaris', { label: 'Polaris', hue: 165 }],
]);

const NEUTRAL_ORIGIN_HUE = 295;

/** The filter value for one app's view. */
export function originFilter(origin: string): OriginFilter {
  return `app:${origin.trim().toLowerCase()}`;
}

/** The origin a filter names, empty for Mine or All. */
export function originValue(filter: OriginFilter): string {
  return filter.startsWith('app:') ? filter.slice('app:'.length) : '';
}

/** The name on a chip and in a row's source line. */
export function originLabel(origin: string): string {
  const key = origin.trim().toLowerCase();
  if (!key) return 'Mine';
  const known = ORIGINS.get(key);
  if (known) return known.label;
  return key
    .split(/[-_\s]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

export function originHue(origin: string): number {
  return ORIGINS.get(origin.trim().toLowerCase())?.hue ?? NEUTRAL_ORIGIN_HUE;
}

export function inOrigin(d: Pick<DocumentSummary, 'origin'>, filter: OriginFilter): boolean {
  if (filter === 'all') return true;
  if (filter === 'mine') return !d.origin.trim();
  return d.origin.trim().toLowerCase() === originValue(filter);
}

export function byOrigin(docs: DocumentSummary[], filter: OriginFilter): DocumentSummary[] {
  return docs.filter((d) => inOrigin(d, filter));
}

/**
 * The origin chips for the shelf: Mine and All always, and an app only when the library holds one of its
 * documents. The known apps keep their order; any other origin follows, sorted, with a neutral glyph.
 */
export function originChips(docs: DocumentSummary[]): OriginChip[] {
  const present = new Set(
    docs.map((d) => d.origin.trim().toLowerCase()).filter((name) => name !== ''),
  );
  const chips: OriginChip[] = [{ id: 'mine', origin: '', label: 'Mine' }];
  for (const [name, known] of ORIGINS) {
    if (present.has(name)) chips.push({ id: originFilter(name), origin: name, label: known.label });
  }
  for (const name of [...present].filter((name) => !ORIGINS.has(name)).sort()) {
    chips.push({ id: originFilter(name), origin: name, label: originLabel(name) });
  }
  chips.push({ id: 'all', origin: '', label: 'All' });
  return chips;
}

/** What the section above the shelf calls itself for the view she is in. */
export function sectionHeading(filter: OriginFilter): string {
  if (filter === 'mine') return 'Books';
  if (filter === 'all') return 'Recent';
  return 'Articles';
}

/** A document that came from another app is an article, not a book cover. */
export function isArticle(d: Pick<DocumentSummary, 'origin'>): boolean {
  return d.origin.trim() !== '';
}

/** A text added in Glimmer has a neutral cover rather than a book's hue (DESIGN.md 5). */
export function isPlainCover(d: Pick<DocumentSummary, 'origin' | 'author' | 'source'>): boolean {
  return (
    !isArticle(d) &&
    d.author.trim() === '' &&
    (d.source === 'paste' || d.source === 'txt' || d.source === 'md')
  );
}

/**
 * The 40 degree rule (D62): a book's tint keeps 40 degrees from the pill hue. If its hue lands within 40
 * degrees of the pill's, it steps to 40 degrees past the pill on the side it was already on. A Chalk pill is
 * neutral (null) and needs no step. Only the tint moves, never the cover.
 */
export function tintHue(bookHue: number, pill: number | null): number {
  const book = normaliseHue(bookHue);
  if (pill === null) return book;
  const pillHue = normaliseHue(pill);
  const delta = ((((book - pillHue + 180) % 360) + 360) % 360) - 180;
  if (Math.abs(delta) >= 40) return book;
  const side = delta < 0 ? -1 : 1;
  return normaliseHue(pillHue + side * 40);
}

function normaliseHue(hue: number): number {
  return ((hue % 360) + 360) % 360;
}

/** Every chunk has its recording. A document with no chunks has nothing to record, so it is not. */
export function isNarrated(d: DocumentSummary): boolean {
  return d.chunks > 0 && d.narrated >= d.chunks;
}

/** What the reader needs to place a document: the counts and the saved position, no title or kind. */
type Shelf = Pick<DocumentSummary, 'progress' | 'chunks'>;

/** The saved position is in the last chunk. Not a claim about the last word: close enough for a shelf. */
export function isFinished(d: Shelf): boolean {
  return d.progress !== null && d.chunks > 0 && d.progress.chunk >= d.chunks - 1;
}

/** Started and not finished. */
export function isReading(d: DocumentSummary): boolean {
  return d.progress !== null && !isFinished(d);
}

/** How far through the document the reader is, 0 to 1. */
export function readFraction(d: Shelf): number {
  if (!d.progress || d.chunks === 0) return 0;
  if (isFinished(d)) return 1;
  return Math.min(1, d.progress.chunk / d.chunks);
}

export function matches(d: DocumentSummary, filter: Filter): boolean {
  switch (filter) {
    case 'all':
      return true;
    case 'reading':
      return isReading(d);
    case 'finished':
      return isFinished(d);
    case 'narrated':
      return isNarrated(d);
    case 'not-narrated':
      return !isNarrated(d);
  }
}

/**
 * The origin, status and search in one pass. The service already lists newest first, and that order is kept.
 * Search looks only inside the origin view she is in, so All searches everything (D62).
 */
export function visible(
  docs: DocumentSummary[],
  filter: Filter,
  query: string,
  origin: OriginFilter = 'all',
): DocumentSummary[] {
  const needle = query.trim().toLowerCase();
  return docs.filter(
    (d) =>
      inOrigin(d, origin) &&
      matches(d, filter) &&
      (needle === '' ||
        d.title.toLowerCase().includes(needle) ||
        d.author.toLowerCase().includes(needle)),
  );
}

/** The document to offer as "Continue": the one read most recently that is not finished. */
export function continueWith(docs: DocumentSummary[]): DocumentSummary | null {
  let best: DocumentSummary | null = null;
  for (const d of docs) {
    if (!isReading(d)) continue;
    // Stamps are fixed-width UTC (2006-01-02T15:04:05.000Z), so string order is time order.
    if (!best || d.progress!.updated_at > best.progress!.updated_at) best = d;
  }
  return best;
}

/** "9 min", "3 h 05 m". Under a minute is "1 min": the shelf never says "0". */
export function formatDuration(ms: number): string {
  const minutes = Math.max(1, Math.round(ms / 60_000));
  if (minutes < 60) return `${minutes} min`;
  const h = Math.floor(minutes / 60);
  return `${h} h ${String(minutes % 60).padStart(2, '0')} m`;
}

/**
 * The job that decides what a book says about itself: one that is running, else the newest that is waiting.
 * The list is newest first, as the service answers it, so the first of each kind is the newest of it.
 */
export function recordingByDoc(jobs: Job[]): Map<string, Job> {
  const out = new Map<string, Job>();
  for (const j of jobs) {
    if (j.state !== 'queued' && j.state !== 'running') continue;
    const have = out.get(j.document);
    if (!have || (have.state === 'queued' && j.state === 'running')) out.set(j.document, j);
  }
  return out;
}

/** Whether anything on the shelf is being recorded, which is the only time the shelf asks again. */
export function anyRecording(jobs: Map<string, Job>): boolean {
  return jobs.size > 0;
}

/**
 * What is happening to a book, then what has happened to it. A job on the box is the present tense and the
 * stored narration is the past (#48), so "Part narrated" is never shown for a book that is being recorded.
 * The percentage is the job's own count, never a guess, and is left off when the job has no total yet.
 */
export function narrationStatus(d: DocumentSummary, job: Job | null = null): string {
  if (job?.state === 'running') {
    if (job.total <= 0) return 'Narrating';
    return `Narrating, ${Math.min(99, Math.floor((job.done / job.total) * 100))}%`;
  }
  if (job?.state === 'queued') return 'Waiting to narrate';
  if (isFinished(d)) return 'Finished';
  if (isNarrated(d)) return 'Narrated';
  if (d.narrated > 0 && d.chunks > 0) {
    // Never "100%" for a document that is short of it.
    return `Part narrated, ${Math.min(99, Math.floor((d.narrated / d.chunks) * 100))}%`;
  }
  return 'Not narrated';
}

/**
 * The line under a title: kind, length, status, and what it cost. Length is audio when there is some, words
 * when not. The price is a fact about the book, so it is on the shelf where the book is, and only when the
 * paid fallback was used at all (D36).
 */
/** Length is audio when there is some and it is complete, words when not. */
export function lengthLabel(d: DocumentSummary): string {
  return d.duration_ms !== null && isNarrated(d)
    ? formatDuration(d.duration_ms)
    : `${d.word_count.toLocaleString('en-US')} words`;
}

export function metaLine(d: DocumentSummary, job: Job | null = null): string {
  const kind = kindLabel(d.source);
  const spent = formatMoney(d.spent_micro_usd);
  const paid = spent ? ` · ${spent} paid` : '';
  return `${kind} · ${lengthLabel(d)} · ${narrationStatus(d, job)}${paid}`;
}

/** The line an article card carries: its length, then listening progress or narration state. */
export function articleMeta(d: DocumentSummary, job: Job | null = null): string {
  const status =
    job?.state === 'running' || job?.state === 'queued'
      ? narrationStatus(d, job)
      : d.progress !== null
        ? isFinished(d)
          ? 'Finished'
          : `Listened ${Math.round(readFraction(d) * 100)}%`
        : narrationStatus(d, job);
  return `${lengthLabel(d)} · ${status}`;
}

/** A row's status: what is happening now, else reading progress, else what has happened to narration. */
export function shelfStatus(d: DocumentSummary, job: Job | null = null): string {
  if (job?.state === 'running' || job?.state === 'queued') return narrationStatus(d, job);
  if (isReading(d)) return `${Math.round(readFraction(d) * 100)}% read`;
  return narrationStatus(d, job);
}

/** The shelf colours a live state with the voice: narrating now, or progress being read. */
export function isLiveStatus(d: DocumentSummary, job: Job | null = null): boolean {
  return job?.state === 'running' || isReading(d);
}

/** The line under a title: who wrote it, when the source says. Nothing is invented for one that does not. */
export function byline(d: DocumentSummary): string {
  return d.author.trim();
}

/** How a source kind is worded on the shelf. A book is not a saved link, and a link is not a book. */
export function kindLabel(source: string): string {
  return KIND[source] ?? 'Text';
}

const KIND: Record<string, string> = {
  paste: 'Text',
  txt: 'Text',
  md: 'Text',
  epub: 'Book',
  url: 'Saved link',
};

/** One letter for the cover tile: the first letter or digit of the title. */
export function coverLetter(title: string): string {
  const m = /[\p{L}\p{N}]/u.exec(title);
  return m ? m[0].toUpperCase() : '·';
}

/** A hue from the id, so a document keeps its color on every device. FNV-1a, which is enough to spread. */
export function coverHue(id: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < id.length; i++) {
    h ^= id.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return (h >>> 0) % 360;
}

/**
 * Every page of a paged endpoint, in order. The service lists fifty at a time behind an opaque cursor, so the
 * whole shelf — which search, the filter pills and Continue all rank against — means following the cursor to
 * the end. A cursor the server hands back twice would loop forever, so a repeated one is treated as the end.
 */
export async function everyPage<T>(
  fetchPage: (cursor: string | null) => Promise<{ items: T[]; next: string | null }>,
): Promise<T[]> {
  const out: T[] = [];
  const followed = new Set<string>();
  let cursor: string | null = null;
  for (;;) {
    const page = await fetchPage(cursor);
    out.push(...page.items);
    if (page.next === null || followed.has(page.next)) return out;
    followed.add(page.next);
    cursor = page.next;
  }
}

/**
 * A count in words: "no sentences" for none, "1 sentence" for one, "1,204 sentences" otherwise. The delete
 * dialog is the one place the numbers are spelled out, so the zero and singular cases are written down rather
 * than left to string concatenation.
 */
export function countWords(n: number, one: string, many: string): string {
  if (n <= 0) return `no ${many}`;
  if (n === 1) return `1 ${one}`;
  return `${n.toLocaleString('en-US')} ${many}`;
}

/**
 * What the delete dialog says, from the service's own measurement. The text and her place go; the recordings
 * stay in the vault, because audio is a cache and text is owned (D10, D32).
 */
export function deleteMessage(w: WouldRemove): string {
  return `This removes the text and your place: ${countWords(w.chunks, 'sentence', 'sentences')} and ${countWords(w.words, 'word', 'words')}. Recordings stay in the vault.`;
}
