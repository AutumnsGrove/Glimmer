// When the player may take up a newer recording of the chapter it is on. Pure, so the awkward cases are
// tested without a browser.
//
// A chapter that is still being narrated is served from a file named for the ordered set of its segments
// (docs/API.md 4), so every sentence that lands is a new URL. Pointing the element at it mid-sentence
// restarts what she is hearing, a word in, which reads as the audio crashing (#47). The newer file is taken
// up when the one playing has nothing left to give, and not before.

/** The little an audio element has to say about where it is. `HTMLAudioElement` satisfies it. */
export interface AtPlayback {
  /** The element reached the end of its file. */
  ended: boolean;
  /** Seconds played of the file loaded now, not of the chapter. */
  currentTime: number;
  /** The file's length in seconds, NaN until the element knows it. */
  duration: number;
}

/** True when nothing more will be heard from the file loaded now. */
export function drained(el: AtPlayback): boolean {
  if (el.ended) return true;
  // A length nobody knows yet is not the end of anything: swapping here is the restart this exists to stop.
  if (!Number.isFinite(el.duration) || el.duration <= 0) return false;
  // A quarter second of slack. `ended` does not fire on every platform until well after the last frame, and
  // a file that close to its end has nothing left worth keeping her on.
  return el.currentTime >= el.duration - 0.25;
}

/**
 * Whether a newer recording may replace the one loaded now.
 *
 * `asked` is a voice she just chose: that one takes over at once, whatever is playing, because it is the
 * swap she is waiting for. Otherwise a player with audio playing keeps its file until it runs out, and a
 * player with nothing playing has nothing to interrupt, so it takes the newer file straight away and can
 * seek in what has been recorded since.
 */
export function takesUpNow(el: AtPlayback, playing: boolean, asked: boolean): boolean {
  if (asked || !playing) return true;
  return drained(el);
}

/**
 * What to do when the file playing runs out. It is the one moment a chapter can be lost: `ready` may have been
 * set by a poll that arrived while the older file was still playing, so a file that ends is not necessarily the
 * whole chapter, whatever the server says about the chapter.
 */
export type AfterEnd = 'part' | 'take-up' | 'wait' | 'next-chapter' | 'stopped';

export interface Ending {
  /** The part playing, from zero, and how many files the chapter has. */
  part: number;
  parts: number;
  /** The newest recording of the chapter is not the file that just ended. */
  newer: boolean;
  /** The server says every sentence of the chapter is recorded. */
  ready: boolean;
  /** She stopped the narration, so nothing asks for more of the book until she asks again. */
  stopped: boolean;
}

export function afterFileEnds(e: Ending): AfterEnd {
  // A stop decides everything below it. Out of audio after a stop is the end of the listen, not a reason to ask
  // for more: this is the one place that would otherwise start a fresh job seconds after she stopped one.
  if (e.stopped) return 'stopped';
  // A chapter recorded in parts is not finished because one part ran out: the next one is on the same clock.
  if (e.parts > 1 && e.part + 1 < e.parts) return 'part';
  // What was recorded since this file was loaded is unheard and belongs to the chapter, so take it up before
  // calling the chapter over. This is the case that used to jump straight to the next chapter.
  if (e.newer) return 'take-up';
  // Out of audio is not out of book: a job may still be running, or a prefix somebody left half done.
  if (!e.ready) return 'wait';
  return 'next-chapter';
}

/**
 * Whether reaching `atMs` in the chapter needs the newer file, because the one loaded stops before it. Used by
 * a seek: while a chapter records, the loaded file is a prefix, and a tap past its end is a request for audio
 * that already exists in the newer one rather than a tap at the end of what is loaded.
 */
export function needsNewerFile(
  atMs: number,
  fileStartMs: number,
  fileDuration: number,
  hasNewer: boolean,
): boolean {
  if (!hasNewer) return false;
  if (!Number.isFinite(fileDuration) || fileDuration <= 0) return false;
  return atMs > fileStartMs + fileDuration * 1000;
}
