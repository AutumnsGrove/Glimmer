// The word timeline and the two lookups the player makes against it. Pure functions, no DOM and no Svelte,
// so the edge cases (docs/TESTING.md section 4) are tested without a browser.
//
// A word is [start, end, startMs, endMs, chunk, index]: UTF-8 byte offsets into the document text,
// milliseconds into the chapter audio, then the sentence number and the word's place in it (docs/API.md 4).

export type Word = readonly [
  start: number,
  end: number,
  startMs: number,
  endMs: number,
  chunk: number,
  index: number,
];

export const START = 0;
export const END = 1;
export const START_MS = 2;
export const END_MS = 3;
export const CHUNK = 4;
export const INDEX = 5;

/**
 * Maps every UTF-8 byte offset in `text` to the UTF-16 index of the character it falls in.
 *
 * The API speaks bytes and JavaScript strings are UTF-16, so any non-ASCII text (curly quotes, an em dash
 * in a quotation, a name with an accent) would put every later word in the wrong place without this. Built
 * once per document; a byte in the middle of a character maps to the start of that character, and the
 * offset one past the last byte maps to `text.length`.
 */
export function byteToIndex(text: string): Uint32Array {
  let bytes = 0;
  for (const ch of text) bytes += utf8Length(ch.codePointAt(0)!);

  const table = new Uint32Array(bytes + 1);
  let b = 0;
  let i = 0;
  for (const ch of text) {
    const n = utf8Length(ch.codePointAt(0)!);
    for (let k = 0; k < n; k++) table[b + k] = i;
    b += n;
    i += ch.length;
  }
  table[bytes] = i;
  return table;
}

/**
 * The other half of `byteToIndex`: maps every UTF-16 index in `text` to the UTF-8 byte offset of the
 * character it is in. Built from `byteToIndex`, so the one conversion stays in this file.
 */
export function indexToByte(text: string): Uint32Array {
  const toIndex = byteToIndex(text);
  const out = new Uint32Array(text.length + 1);
  let previous = -1;
  for (let b = 0; b < toIndex.length; b++) {
    const i = toIndex[b]!;
    if (i !== previous) {
      out[i] = b;
      previous = i;
    }
  }
  out[text.length] = toIndex.length - 1;
  return out;
}

function utf8Length(cp: number): number {
  if (cp < 0x80) return 1;
  if (cp < 0x800) return 2;
  if (cp < 0x10000) return 3;
  return 4;
}

/**
 * The word to highlight at `ms` into the audio: the last word that has started, or -1 before the first.
 *
 * Between sentences, and after the last word, the highlight stays where it was rather than vanishing, so
 * it does not flicker on a pause and the pill is still on the last word when the narration ends. The same
 * holds for a timeline that ends before the audio does (a prefix while a job runs).
 */
export function wordAtTime(words: readonly Word[], ms: number): number {
  let lo = 0;
  let hi = words.length - 1;
  let found = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    if (words[mid]![START_MS] <= ms) {
      found = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return found;
}

/**
 * The word a tap at byte `offset` of the text means: the last word that starts at or before it, or the
 * first word for a tap before any. A tap on the space after a word, or on punctuation, is the word it
 * trails; this is the closest thing to what a thumb meant. -1 only when there are no words.
 */
export function wordAtOffset(words: readonly Word[], offset: number): number {
  if (words.length === 0) return -1;
  let lo = 0;
  let hi = words.length - 1;
  let found = 0;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    if (words[mid]![START] <= offset) {
      found = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return found;
}

/** The word a stored position (`progress`: sentence and place in it) points at, or -1 if it is not narrated. */
export function wordAtPosition(words: readonly Word[], chunk: number, index: number): number {
  let lo = 0;
  let hi = words.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    const w = words[mid]!;
    if (w[CHUNK] === chunk && w[INDEX] === index) return mid;
    if (w[CHUNK] < chunk || (w[CHUNK] === chunk && w[INDEX] < index)) lo = mid + 1;
    else hi = mid - 1;
  }
  return -1;
}

/** The first word of sentence `chunk`, or -1 if the timeline does not reach it (it is a prefix). */
export function firstWordOfChunk(words: readonly Word[], chunk: number): number {
  let lo = 0;
  let hi = words.length - 1;
  let found = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    if (words[mid]![CHUNK] >= chunk) {
      found = mid;
      hi = mid - 1;
    } else {
      lo = mid + 1;
    }
  }
  return found >= 0 && words[found]![CHUNK] === chunk ? found : -1;
}

/**
 * Whether a newly loaded file should start playing. A pause is a pause: `autoplay` on its own must not start
 * the audio, because a poll that finds a longer timeline passes it while she is listening, and she may have
 * paused a moment before. Only something that asked for playback (`playWhenReady`) makes it play.
 */
export function resumeAfterLoad(
  state: { playing: boolean; waiting: boolean; playWhenReady: boolean },
  autoplay: boolean,
): boolean {
  return state.playing || state.waiting || (autoplay && state.playWhenReady);
}

/** One file of a chapter recorded in parts, with how long it runs. The parts are in play order. */
export interface Part {
  audio: string;
  duration_ms: number;
}

/** The part a chapter position falls in, or the last one when the position is past the end. */
export function partAt(parts: readonly Part[], ms: number): number {
  let at = 0;
  for (let i = 0; i < parts.length; i++) {
    const end = at + parts[i]!.duration_ms;
    if (ms < end) return i;
    at = end;
  }
  return Math.max(0, parts.length - 1);
}

/** Where a part begins on the chapter's clock, which is what its own currentTime is added to. */
export function partStart(parts: readonly Part[], index: number): number {
  let at = 0;
  for (let i = 0; i < index && i < parts.length; i++) at += parts[i]!.duration_ms;
  return at;
}
