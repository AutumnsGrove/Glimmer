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
