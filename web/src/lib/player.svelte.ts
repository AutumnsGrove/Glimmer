// The player: one document, one audio element, and the state the reading pane and the transport draw.
//
// Three things here are easy to get wrong, and each has a reason:
//  - The timeline is a prefix while a job runs, and every new length is a new immutable audio URL
//    (docs/API.md 4). A newer file is taken up when the one playing runs out, or when a seek asks for audio
//    past its end, never in the middle of a sentence, because a swap restarts the audio (#47).
//  - Speed is `playbackRate` and nothing else (AGENTS.md). Nothing in here writes audio.
//  - The highlight follows `audio.currentTime` on animation frames, not on `timeupdate`, which fires about
//    four times a second and would make the pill visibly lag a fast reader.

import { api, messageOf, type Doc, type Job, type Timeline } from './api.ts';
import { afterFileEnds, needsNewerFile, takesUpNow } from './audio.ts';
import { chapterTitle, nextChapter, type Place } from './chapters.ts';
import { adoptionFor } from './session.ts';
import { buildLayout, type Paragraph } from './layout.ts';
import {
  byteToIndex,
  firstWordOfChunk,
  partAt,
  partStart,
  resumeAfterLoad,
  wordAtPosition,
  wordAtTime,
  CHUNK,
  INDEX,
  START_MS,
  type Part,
  type Word,
} from './timeline.ts';

const POLL_MS = 1000;
const SAVE_MS = 5000;

export const RATES = [0.75, 1, 1.25, 1.5, 1.75, 2] as const;

export class Player {
  // Large, replaced whole and never mutated: `raw` keeps Svelte from wrapping tens of thousands of words in
  // proxies.
  doc = $state.raw<Doc | null>(null);
  words = $state.raw<Word[]>([]);
  paragraphs = $state.raw<Paragraph[]>([]);
  /**
   * Every job narrating this document, newest first, as the server has it. A job belongs to the document, not to
   * the chapter on screen, so moving to another chapter or reloading the page does not lose sight of one (#48).
   */
  jobs = $state.raw<Job[]>([]);

  loading = $state(true);
  error = $state('');
  chunks = $state(0);
  narrated = $state(0);
  ready = $state(false);
  /** True once any narrated audio is loaded, so the transport can tell "nothing yet" from "paused". */
  hasAudio = $state(false);

  /** Index into `words` of the word being read, or -1 before the first. */
  current = $state(-1);
  playing = $state(false);
  /** The audio ran out while more is still being narrated; it resumes by itself when more arrives. */
  waiting = $state(false);
  /**
   * She stopped the narration, so nothing asks for more of the book on its own: not the end of a file, not the
   * end of a chapter. Cleared the moment she asks for narration again, and by opening another chapter or
   * another document, because both of those are her asking.
   */
  stopped = $state(false);
  rate = $state(1);
  positionMs = $state(0);
  durationMs = $state(0);
  /** The voice being heard, and the one just asked for while its first sentences are still being recorded. */
  voice = $state('');
  /** The chapter on screen. A chapter is one timeline and one audio file (docs/API.md 4). */
  chapter = $state(0);
  switchingTo = $state<string | null>(null);
  /** The job recording the voice `switchingTo` waits for, so stopping that job can abandon the switch rather than
   *  leave it pending to take over later with audio she cancelled. Not reactive: nothing draws it. */
  private switchJob = '';
  /** The newest audio the server has for the chapter on screen, which may not be the file playing (see
   *  `takeUp`). The end of the file and a seek past its end are the two moments it is taken up. */
  private latest = '';

  private id = '';
  // The chapter on screen: its slice of the document text, where that slice begins in the whole text, and the
  // table from bytes to UTF-16 indexes over it. The whole book is never held, so a long one costs one chapter.
  private text = '';
  private textStart = 0;
  private map: Uint32Array = new Uint32Array(1);
  private audio = new Audio();
  private src = '';
  // A chapter recorded whole by the paid fallback may arrive in parts that cannot be joined, so the chapter
  // clock is kept here and the element only ever plays one part of it.
  private parts: readonly Part[] = [];
  private partIndex = 0;
  private partStartMs = 0;
  private resumeMs: number | null = null;
  private playWhenReady = false;
  private poll: ReturnType<typeof setTimeout> | null = null;
  private saver: ReturnType<typeof setInterval> | null = null;
  private frame = 0;
  private lock: WakeLockSentinel | null = null;
  private lastSaved = '';
  // The sentence and word a link put her on, as `chunk:word`, until she does something there. It is not where she
  // has settled, so it is never written as her position: a link she followed must not replace her own place (D41).
  private linkedKey = '';
  // True from a link opening a chapter until the first audio load puts a word under her: that word is where the
  // link left her and not where she settled, so it becomes `linkedKey` rather than her position (D41).
  private landing = false;
  // Set when the route is left. A fetch cannot be cancelled once it is on its way, so every continuation
  // checks this before it touches the audio, the layout or the poll timer.
  private destroyed = false;
  // Bumped whenever the chapter changes, so a fetch for the chapter she just left cannot draw into the new one.
  private epoch = 0;

  constructor() {
    this.audio.preload = 'auto';
    this.audio.addEventListener('play', () => {
      // Playing from the linked sentence is settling there, so from here it is her place.
      this.linkedKey = '';
      this.playing = true;
      this.waiting = false;
      this.tick();
      void this.holdAwake();
      this.sessionState('playing');
      this.saver ??= setInterval(() => this.save(), SAVE_MS);
    });
    this.audio.addEventListener('pause', () => {
      this.playing = false;
      cancelAnimationFrame(this.frame);
      this.releaseAwake();
      this.sessionState('paused');
      if (this.saver) clearInterval(this.saver);
      this.saver = null;
      this.save();
    });
    this.audio.addEventListener('ended', () => {
      switch (
        afterFileEnds({
          part: this.partIndex,
          parts: this.parts.length,
          newer: this.latest !== '' && this.latest !== this.src,
          ready: this.ready,
          stopped: this.stopped,
        })
      ) {
        case 'part': {
          // A chapter recorded in parts is not finished because one part ran out: carry on into the next, on the
          // same clock, without treating it as a new chapter.
          const nextPart = this.partIndex + 1;
          this.playWhenReady = true;
          this.start(
            this.parts[nextPart]!.audio,
            partStart(this.parts, nextPart),
            partStart(this.parts, nextPart),
            true,
          );
          return;
        }
        case 'take-up':
          // The chapter grew while this file played, so the rest of it is in a newer file: continue there at the
          // position the file stopped, rather than call a chapter with more audio in it finished.
          //
          // It has to say it means to play. Reaching the end fires `pause` before `ended`, so `playing` is already
          // false by now and `playWhenReady` is what carries the intent into the load. Without this the newer
          // file loads paused at the boundary and the audio stops at the end of every prefix.
          //
          // This line is the one piece of the branch no test reaches: `web/` has no DOM harness, so the element's
          // handlers cannot be run here, and `resumeAfterLoad` already covers what it is passed. Check it on the
          // device: a chapter that is still recording must carry on at the boundary instead of stopping.
          this.playWhenReady = true;
          this.load(this.latest, true);
          return;
        case 'wait':
          // With a job covering this chapter, wait for the next piece. With none the chapter is a recorded
          // prefix somebody left half done, so ask for the rest rather than sit on it: the transport offers no
          // Listen button once there is any audio.
          //
          // The test is the job, not the poll timer: the timer belongs to the document and runs while any job
          // does, so a job on another chapter used to leave this chapter waiting for audio nothing was
          // recording (review, #91).
          this.waiting = true;
          if (!this.job && this.chunks > 0) void this.narrate();
          return;
        case 'next-chapter': {
          // A chapter finished: carry on into the next, narrating it first if it has nothing yet.
          const next = nextChapter(this.doc?.chapters.length ?? 0, this.chapter);
          if (next !== null) void this.openChapter(next, true);
          return;
        }
        case 'stopped':
          // Out of audio after a stop is the end of the listen. Nothing here asks for more, which is the whole
          // point of the stop: the job is cancelled and the book does not start itself again behind it.
          this.waiting = false;
          return;
      }
    });
    // The browser drops a screen wake lock whenever the page is hidden, so take it again on return.
    document.addEventListener('visibilitychange', this.onVisible);
    if (typeof navigator !== 'undefined' && 'mediaSession' in navigator) {
      this.sessionAction('play', () => {
        if (this.audio.paused) this.toggle();
      });
      this.sessionAction('pause', () => {
        if (!this.audio.paused) this.toggle();
      });
      this.sessionAction('previoustrack', () => this.sentence(-1));
      this.sessionAction('nexttrack', () => this.sentence(1));
      this.sessionAction('seekbackward', () => this.skip(-15000));
      this.sessionAction('seekforward', () => this.skip(15000));
    }
    this.audio.addEventListener('durationchange', () => {
      // With parts, the element's duration is one part's; the timeline carries the chapter's total.
      if (this.parts.length === 0 && Number.isFinite(this.audio.duration))
        this.durationMs = this.audio.duration * 1000;
    });
  }

  /**
   * Opens a document. `chapter` is one a link asked for (`?chapter=3`), and it wins over the saved position,
   * because a link that names a chapter is a request for that chapter. An index the document does not have is
   * not: a stale link falls back to where she was rather than opening nothing.
   *
   * `place` is a sentence a link named (`?chunk=146&word=2`). It lands there, paused and without moving her saved
   * position, when the sentence is in the chapter that opens and has been recorded, whether the book is opening
   * or is already the one the tab holds. Otherwise it is ignored and the book opens where she left off, which is
   * what a stale link should do. A place carries no chapter of its own, so it is looked for in the chapter that
   * opens: the one `chapter` names, else the saved one.
   */
  async open(id: string, chapter: number | null = null, place: Place | null = null) {
    // Returning to the reader adopts the player already running: no reload, no seek (D41). A link naming another
    // chapter still moves, and does not start playing: the link asked where to open, not to listen.
    if (adoptionFor(this.id, id) === 'keep' && this.doc) {
      if (chapter !== null && chapter !== this.chapter && chapter < this.doc.chapters.length)
        await this.openChapter(chapter, false, false, place);
      else if (place) this.landOn(place);
      return;
    }
    // Opening another document saves the one playing before the swap.
    if (this.id) this.save();
    this.reset();
    // `reset` bumps the epoch; this call only applies while it is still the current one, so a document
    // abandoned before its requests land cannot overwrite the one that replaced it.
    const epoch = this.epoch;
    this.id = id;
    this.loading = true;
    this.error = '';
    try {
      const doc = await api.getDocument(id);
      if (this.destroyed || epoch !== this.epoch) return;
      this.doc = doc;
      this.voice = doc.voice;
      // Open where the link said, else where she left off, which may not be the first chapter.
      const saved = doc.progress?.chapter ?? 0;
      const named = chapter !== null && chapter < doc.chapters.length;
      this.landing = named;
      const asked = named ? chapter : saved;
      this.chapter = asked < doc.chapters.length ? asked : 0;
      const timeline = await api.getTimeline(id, this.chapter, undefined, true);
      if (this.destroyed || epoch !== this.epoch) return;
      // Before the audio loads, so the load starts where the listener left off and does not start at zero.
      this.restore(timeline.words, place);
      this.apply(timeline, false);
      // A job for this document may already be running, from this tab before a reload or from another device:
      // adopting it is what makes progress visible and the stop reachable after a reload (#48).
      void this.refreshJobs();
    } catch (e) {
      if (!this.destroyed && epoch === this.epoch) this.error = messageOf(e);
    } finally {
      if (!this.destroyed && epoch === this.epoch) this.loading = false;
    }
  }

  /** Starts narration, and playback as soon as the first sentences exist. */
  async narrate() {
    this.error = '';
    // She is asking again, so the stop no longer holds: the files it left behind are exactly what this reuses.
    this.stopped = false;
    const id = this.id;
    const epoch = this.epoch;
    try {
      const { job } = await api.narrate(id, {
        voice: this.voice || undefined,
        chapter: this.chapter,
      });
      if (this.destroyed || epoch !== this.epoch) return;
      this.playWhenReady = true;
      this.follow(job);
    } catch (e) {
      if (!this.destroyed && epoch === this.epoch) this.error = messageOf(e);
    }
  }

  /**
   * Asks for the document in another voice. The old audio keeps playing until the new voice has recorded
   * far enough to take over from where she is, then the source is swapped at that position (see `apply`).
   * Nothing is discarded: the old recordings stay, so going back costs nothing (D10, D30).
   */
  async setVoice(voice: string) {
    if (!voice || voice === this.voice || voice === this.switchingTo) return;
    this.error = '';
    this.stopped = false;
    const id = this.id;
    const epoch = this.epoch;
    try {
      const { job } = await api.narrate(id, {
        voice,
        model: this.doc?.model,
        chapter: this.chapter,
      });
      if (this.destroyed || epoch !== this.epoch) return;
      this.switchingTo = voice;
      this.switchJob = job.id;
      // Carry on only if she was listening: choosing a voice while paused must not start the audio.
      this.playWhenReady = this.playing;
      this.follow(job);
    } catch (e) {
      if (!this.destroyed && epoch === this.epoch) this.error = messageOf(e);
    }
  }

  /**
   * Moves to another chapter: its own timeline, its own audio. With `play`, it starts as soon as there is
   * something to hear, and narrates the chapter first if nobody has. Without it, it waits for a tap.
   *
   * `remember` is false for a chapter a link named: a link she followed is not a page she has settled into, and
   * the shelf's Resume should still take her back to her own place. Anything she opens in the reader is.
   * `place` is a sentence that link named, landed on as `open` does.
   */
  async openChapter(n: number, play = false, remember = true, place: Place | null = null) {
    const count = this.doc?.chapters.length ?? 0;
    if (n === this.chapter || n < 0 || n >= count) return;
    const epoch = ++this.epoch;
    this.stopped = false;
    this.chapter = n;
    this.updateSession();
    // Everything of the old chapter goes: its audio and its words. The jobs and the poll stay, because a job
    // belongs to the document and may cover this chapter too (#48).
    this.audio.pause();
    this.audio.removeAttribute('src');
    this.audio.load();
    this.src = '';
    this.latest = '';
    this.switchingTo = null;
    this.switchJob = '';
    this.hasAudio = false;
    this.ready = false;
    this.waiting = false;
    this.playing = false;
    this.words = [];
    this.paragraphs = [];
    this.text = '';
    this.textStart = 0;
    this.current = -1;
    this.linkedKey = '';
    this.landing = !remember;
    this.positionMs = 0;
    this.durationMs = 0;
    this.resumeMs = null;
    this.playWhenReady = play;
    this.error = '';
    window.scrollTo({ top: 0 });
    try {
      const timeline = await api.getTimeline(this.id, n, this.voice, true);
      if (this.destroyed || epoch !== this.epoch) return;
      // Before the audio loads, so the load starts on the sentence the link named and not at zero.
      if (place) this.restore(timeline.words, place);
      this.apply(timeline, play);
      if (remember) this.rememberChapter(timeline);
      // Not `narrated === 0`: a chapter that is only partly recorded — a job that stopped midway, or a
      // "narrate the rest" still running — plays its prefix and then ends, and nothing would ask for more.
      // A chapter with nothing speakable in it has no audio to end, and narrate() would be refused, so it is
      // left alone.
      if (play && timeline.chunks > 0 && !timeline.ready) await this.narrate();
    } catch (e) {
      if (!this.destroyed && epoch === this.epoch) this.error = messageOf(e);
    }
  }

  /** Narrates every chapter that is not recorded yet, in the voice she is hearing. `paid` asks the paid
   *  chapter entry explicitly instead of the auto chain. */
  async narrateRest(paid = false) {
    this.error = '';
    this.stopped = false;
    const id = this.id;
    const epoch = this.epoch;
    try {
      const { job } = await api.narrate(id, {
        voice: this.voice || undefined,
        route: paid ? 'paid' : undefined,
      });
      if (this.destroyed || epoch !== this.epoch) return;
      this.follow(job);
    } catch (e) {
      if (!this.destroyed && epoch === this.epoch) this.error = messageOf(e);
    }
  }

  /**
   * Asks for the chapter on screen to be recorded in the voice it is read in, without starting playback. That is
   * the difference from `narrate`, which is Listen: this one is for "record this chapter", whether she is
   * listening or reading silently. A chapter with everything already recorded finishes at once (D10).
   */
  async recordChapter({ paid = false, fresh = false }: { paid?: boolean; fresh?: boolean } = {}) {
    this.error = '';
    this.stopped = false;
    const id = this.id;
    const epoch = this.epoch;
    try {
      const { job } = await api.narrate(id, {
        voice: this.voice || undefined,
        model: this.doc?.model,
        route: paid ? 'paid' : undefined,
        fresh: fresh || undefined,
        chapter: this.chapter,
      });
      if (this.destroyed || epoch !== this.epoch) return;
      this.follow(job);
    } catch (e) {
      if (!this.destroyed && epoch === this.epoch) this.error = messageOf(e);
    }
  }

  /**
   * Stops a job narrating this document, between sentences, and stops listening to it: playback pauses and
   * nothing asks for more of this book until she asks again. Nothing is discarded: the sentences already
   * recorded stay in the vault, so asking again reuses them and spends nothing on them (D10).
   *
   * The flag is set before the request, because the end of the file can arrive while it is in flight, and a
   * chapter that starts itself again in that window is exactly the spending a stop exists to prevent.
   */
  async stop(id = this.job?.id ?? this.jobs[0]?.id) {
    if (!id) return;
    this.error = '';
    // Stopping the job that covers the page she is hearing ends the listen: playback pauses, and nothing asks for
    // more until she asks again. The stop flag is set before the request, because the end of the file can arrive
    // while the cancel is in flight. Stopping a job for another chapter does neither: that chapter's audio keeps
    // playing, and `take-up` still picks up whatever the covering job records (review, #91).
    const covering = id === this.job?.id;
    if (covering) {
      this.stopped = true;
      this.playWhenReady = false;
      this.waiting = false;
      this.audio.pause();
    }
    try {
      const { job: stopped } = await api.cancelJob(id);
      if (this.destroyed) return;
      // The stop may have been for the job recording a voice she asked for. Leaving that switch pending would let
      // a later sentence of some other job fetch it and move her into the voice she just stopped (review, #91).
      if (stopped.id === this.switchJob) {
        this.switchingTo = null;
        this.switchJob = '';
      }
      // Out of the list at once, so Stop cannot be pressed twice, and the chapter is read again for whatever it
      // had recorded. The poll would find the same thing a second later.
      this.jobs = this.jobs.filter((j) => j.id !== stopped.id);
      if (this.jobs.length === 0 && this.poll) {
        clearTimeout(this.poll);
        this.poll = null;
      }
      if (!this.ready) await this.reloadTimeline();
    } catch (e) {
      this.error = messageOf(e);
    }
  }

  toggle() {
    if (!this.src) return;
    if (this.audio.paused) void this.audio.play().catch(() => (this.playing = false));
    else this.audio.pause();
  }

  seekWord(i: number) {
    const w = this.words[i];
    if (!w || !this.src) return;
    this.seekMs(w[START_MS]);
  }

  /**
   * Moves to a position. `settle` is false for a link landing: the move is the link's and not hers, so it is
   * neither kept as the place the link named nor written as her position until she plays or seeks herself.
   */
  seekMs(ms: number, settle = true) {
    if (!this.src) return;
    // A seek past the end of the loaded file is inside audio that already exists in a newer one. Take it up and
    // start there, rather than clamp the tap to the end of the file this player happens to hold.
    if (needsNewerFile(ms, this.partStartMs, this.audio.duration, this.latest !== this.src)) {
      this.resumeMs = ms;
      this.load(this.latest, this.playing);
      return;
    }
    const clamped = Math.max(0, Math.min(ms, this.durationMs || ms));
    const index = this.parts.length > 0 ? partAt(this.parts, clamped) : 0;
    if (index !== this.partIndex) {
      // Another part: the element has to load it and start inside it, at the chapter position asked for.
      this.start(this.parts[index]!.audio, partStart(this.parts, index), clamped, false);
      return;
    }
    const inside = clamped - this.partStartMs;
    this.audio.currentTime = inside / 1000;
    this.positionMs = clamped;
    this.current = wordAtTime(this.words, clamped);
    if (settle) {
      // A seek is her doing, so wherever it lands is hers, even the sentence a link named.
      this.linkedKey = '';
      this.save();
    }
  }

  /**
   * A link naming a sentence, followed while the tab already holds the book. The audio stops, because a link says
   * where to open and never to listen, the word is put under her without a save, and it is held as the link's
   * until she plays or seeks. A sentence this chapter does not have, or has not recorded, is left alone.
   */
  private landOn(place: Place) {
    const i = wordAtPosition(this.words, place.chunk, place.word);
    const w = this.words[i];
    if (!w || !this.src) return;
    this.audio.pause();
    // The element's `pause` event arrives later, and a seek that needs a newer file or another part reads these
    // now to decide whether to carry on playing. A link must never start the audio, so they are cleared first.
    this.playing = false;
    this.waiting = false;
    this.playWhenReady = false;
    this.seekMs(w[START_MS], false);
    this.linkedKey = `${w[CHUNK]}:${w[INDEX]}`;
  }

  /**
   * Previous or next sentence. Going back from the middle of a sentence returns to its start first, as a
   * music player's back button does, and only a second press goes to the sentence before.
   */
  sentence(direction: 1 | -1) {
    const w = this.words[this.current];
    if (!w) return;
    let target = w[CHUNK] + direction;
    if (direction === -1 && w[INDEX] > 0) target = w[CHUNK];
    const i = firstWordOfChunk(this.words, Math.max(0, target));
    if (i >= 0) this.seekWord(i);
  }

  skip(deltaMs: number) {
    this.seekMs(this.chapterMs() + deltaMs);
  }

  setRate(rate: number) {
    this.rate = rate;
    // Both: a new `src` resets `playbackRate` to the default, so the default has to hold the choice too.
    this.audio.defaultPlaybackRate = rate;
    this.audio.playbackRate = rate;
  }

  destroy() {
    if (this.destroyed) return;
    this.destroyed = true;
    document.removeEventListener('visibilitychange', this.onVisible);
    this.save();
    this.reset();
  }

  /** A document was deleted: if it is the one loaded, stop it and clear the state without saving progress
   *  to something that no longer exists. */
  forget(id: string) {
    if (this.doc?.id !== id && this.id !== id) return;
    this.id = '';
    this.reset();
  }

  /** Stops whatever is playing and clears the document's state, without making the player unusable. */
  private reset() {
    this.audio.pause();
    this.audio.removeAttribute('src');
    this.audio.load();
    cancelAnimationFrame(this.frame);
    if (this.poll) clearTimeout(this.poll);
    if (this.saver) clearInterval(this.saver);
    this.poll = null;
    this.saver = null;
    this.releaseAwake();
    this.doc = null;
    this.words = [];
    this.paragraphs = [];
    // The chapter text belongs to the document that was open: a timeline that arrives without text must never
    // be laid over the last book's.
    this.text = '';
    this.textStart = 0;
    this.map = new Uint32Array(1);
    this.jobs = [];
    this.stopped = false;
    this.chapter = 0;
    this.current = -1;
    this.linkedKey = '';
    this.landing = false;
    this.hasAudio = false;
    this.ready = false;
    this.playing = false;
    this.waiting = false;
    this.positionMs = 0;
    this.durationMs = 0;
    this.resumeMs = null;
    this.playWhenReady = false;
    this.switchingTo = null;
    this.switchJob = '';
    this.voice = '';
    this.error = '';
    this.loading = true;
    this.src = '';
    this.latest = '';
    this.parts = [];
    this.partIndex = 0;
    this.partStartMs = 0;
    this.epoch++;
    this.sessionState('none');
  }

  /** The lock screen's now-playing: the book and its chapter, and what it can do. */
  private updateSession() {
    if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
    if (typeof MediaMetadata === 'undefined') return;
    const c = this.doc && this.doc.chapters.length > 1 ? this.doc.chapters[this.chapter] : null;
    navigator.mediaSession.metadata = new MediaMetadata({
      title: this.doc?.title ?? 'Glimmer',
      artist: c ? chapterTitle(c) : '',
      album: 'Glimmer',
    });
  }

  private sessionAction(action: MediaSessionAction, handler: MediaSessionActionHandler) {
    try {
      navigator.mediaSession.setActionHandler(action, handler);
    } catch {
      // A browser that does not offer this action still has the others.
    }
  }

  private sessionState(state: MediaSessionPlaybackState) {
    if (typeof navigator !== 'undefined' && 'mediaSession' in navigator) {
      navigator.mediaSession.playbackState = state;
    }
  }

  /** Takes a timeline in. `autoplay` is true when this is the audio the listener asked for. */
  private apply(t: Timeline, autoplay: boolean) {
    this.updateSession();
    // The chapter's text arrives with the first timeline of a chapter and is kept for the polls that follow.
    if (t.text !== undefined) {
      this.text = t.text;
      this.textStart = t.text_start ?? 0;
      this.map = byteToIndex(t.text);
    }
    // A voice she just asked for is the one swap that cannot wait: it takes over the moment its recording
    // reaches her word, and that is the point of asking.
    const asked = this.switchingTo !== null;
    if (asked && !this.takeOver(t)) return;
    this.chunks = t.chunks;
    this.narrated = t.narrated;
    this.ready = t.ready;
    // A timeline of the same length is the same timeline; do not rebuild tens of thousands of spans for it.
    // No paragraphs is the exception: a document nobody has narrated yet has no words at all, and the text
    // still has to be on screen before its first sentence exists.
    if (t.words.length !== this.words.length || this.paragraphs.length === 0) {
      this.words = t.words;
      this.paragraphs = this.layout(t.words);
    }
    const parts = t.parts ?? [];
    if (parts.length > 0) {
      this.parts = parts;
      this.durationMs = t.duration_ms;
      // Applied again on a poll while she listens: only reload when the file she is on is not the one here.
      const at = this.resumeMs ?? this.positionMs;
      const index = partAt(parts, at);
      this.latest = parts[index]!.audio;
      if (parts[index]!.audio !== this.src) {
        this.start(parts[index]!.audio, partStart(parts, index), at, autoplay);
      }
      return;
    }
    this.parts = [];
    this.partIndex = 0;
    this.partStartMs = 0;
    // The chapter's recorded length, which is the newer file's length even while an older one is playing. It is
    // what the seek bar covers and what a seek is clamped to, so it has to be the recording's, not the file's.
    this.durationMs = t.duration_ms;
    this.latest = t.audio ?? '';
    if (t.audio) this.takeUp(t.audio, autoplay, asked);
  }

  /**
   * Points the element at the chapter's newest audio. While she listens, a file is only replaced once it has
   * run out: a chapter still being narrated is a new file every sentence, and swapping to it mid-sentence
   * restarts the audio a word in (#47). The newer URL is kept in `latest`, and the end of the file and a seek
   * past its end are where it is taken up. A player with nothing playing has nothing to interrupt, so a paused
   * one takes the newer file at once and can seek in what has been recorded since.
   */
  private takeUp(url: string, autoplay: boolean, asked: boolean) {
    if (url === this.src) return;
    if (takesUpNow(this.audio, this.playing, asked)) this.load(url, autoplay);
  }
  /**
   * The job that touches what she is hearing: the one for the chapter on screen, else a whole-book job, and
   * nothing else. Derived from `jobs` rather than assigned, so starting one job cannot quietly take the stop
   * control away from another (the bug review found in slice 2).
   *
   * A job for another chapter is deliberately not this one: it does not narrate the page she is on, so the
   * transport must not claim it does, and the Listen button has to stay available for the chapter on screen.
   * The book tab lists every job, which is where the other chapter's is shown.
   */
  get job(): Job | null {
    return (
      this.jobs.find((j) => j.chapter === this.chapter) ??
      this.jobs.find((j) => j.chapter === null) ??
      null
    );
  }

  /** The text of the chapter on screen, with the timeline's words in it. */
  private layout(words: Word[]) {
    return buildLayout(this.text, words, this.map, undefined, this.textStart);
  }

  /**
   * A timeline of the voice just asked for. It takes over once it reaches the word she is on, and the audio
   * then continues from that same word; until then the old voice plays on. Returns whether to go on applying.
   */
  private takeOver(t: Timeline): boolean {
    const here = this.words[this.current];
    // Another voice may split a sentence into other words, so fall back to the start of her sentence.
    let at = t.words.length > 0 ? 0 : -1;
    if (here) {
      at = wordAtPosition(t.words, here[CHUNK], here[INDEX]);
      if (at < 0) at = firstWordOfChunk(t.words, here[CHUNK]);
    }
    // Not there yet. Nothing still recording, and a timeline that does not reach her (nothing speakable), takes
    // over anyway.
    if (at < 0 && this.jobs.length > 0) return false;
    this.voice = this.switchingTo!;
    this.switchingTo = null;
    this.switchJob = '';
    // A new voice is a new set of timings even when there are as many words as before.
    this.words = t.words;
    this.paragraphs = this.layout(t.words);
    if (at >= 0) {
      this.resumeMs = t.words[at]![START_MS];
      this.current = at;
    }
    return true;
  }

  private load(url: string, autoplay: boolean) {
    this.start(url, 0, this.resumeMs ?? this.chapterMs(), autoplay);
  }

  /** Loads one file, part or whole chapter, and starts `atChapterMs` into the chapter. */
  private start(url: string, startsAt: number, atChapterMs: number, autoplay: boolean) {
    const at = Math.max(0, Math.min(atChapterMs, this.durationMs || atChapterMs)) - startsAt;
    const carryOn = resumeAfterLoad(
      { playing: this.playing, waiting: this.waiting, playWhenReady: this.playWhenReady },
      autoplay,
    );
    this.resumeMs = null;
    this.src = url;
    this.latest = url;
    this.hasAudio = true;
    this.partStartMs = startsAt;
    this.partIndex = this.parts.length > 0 ? partAt(this.parts, atChapterMs) : 0;
    this.audio.src = url;
    this.audio.defaultPlaybackRate = this.rate;
    this.audio.playbackRate = this.rate;
    this.audio.addEventListener(
      'loadedmetadata',
      () => {
        const inside = Math.max(0, at) / 1000;
        this.audio.currentTime = inside;
        this.positionMs = startsAt + inside * 1000;
        this.current = wordAtTime(this.words, this.positionMs);
        if (this.landing) {
          // A link opened this chapter: the word under her is where it left her, not a place she has settled.
          this.landing = false;
          const w = this.words[this.current];
          if (w) this.linkedKey = `${w[CHUNK]}:${w[INDEX]}`;
        }
        if (carryOn) {
          this.playWhenReady = false;
          // A play() outside the tap that asked for it can be refused (iOS); then it simply waits paused.
          void this.audio.play().catch(() => (this.playing = false));
        }
      },
      { once: true },
    );
  }

  /**
   * A chapter she opened is where she is, even before a word has played. Without this a reload reopens wherever
   * the last *played* word was, which is how a job on chapter 4 came back as the Prologue (#48).
   */
  private rememberChapter(timeline: Timeline) {
    if (this.current >= 0 || !this.id) return;
    // A chapter nobody has recorded has no words to point at, so its first sentence is where she is: without
    // this, opening chapter 4 and going back to the shelf still resumes the Prologue (#48).
    const w = timeline.words[0];
    const chunk = w ? w[CHUNK] : timeline.first_chunk;
    if (chunk === undefined || chunk < 0) return;
    const word = w ? w[INDEX] : 0;
    const key = `${chunk}:${word}`;
    if (key === this.lastSaved) return;
    this.lastSaved = key;
    // A convenience, like every save: a failure must never interrupt the reader.
    api.saveProgress(this.id, chunk, word).catch(() => (this.lastSaved = ''));
  }

  /** Where the listener left off, as a pending seek that the first audio load applies. */
  private restore(words: readonly Word[], place: Place | null = null) {
    const linked = place ? wordAtPosition(words, place.chunk, place.word) : -1;
    if (linked >= 0) {
      const w = words[linked]!;
      this.linkedKey = `${w[CHUNK]}:${w[INDEX]}`;
      this.current = linked;
      this.resumeMs = w[START_MS];
      this.positionMs = this.resumeMs;
      return;
    }
    const p = this.doc?.progress;
    if (!p) return;
    const i = wordAtPosition(words, p.chunk, p.word);
    if (i < 0) return;
    this.current = i;
    this.resumeMs = words[i]![START_MS];
    this.positionMs = this.resumeMs;
  }

  /**
   * Polls what is narrating the document: one timer for the document rather than one per job, because that is
   * the question the transport and the book tab both ask. It keeps asking while anything is, and stops when
   * nothing is.
   */
  private pollJobs() {
    if (this.poll) clearTimeout(this.poll);
    const id = this.id;
    const step = async () => {
      this.poll = null;
      // Checked on the way in and again on the way out: a poll already in flight when the route is left would
      // otherwise re-arm the timer and keep asking for a page nobody is on.
      if (this.destroyed) return;
      let jobs: Job[];
      try {
        jobs = (await api.activeJobs(id)).jobs;
      } catch {
        // A list that could not be read says nothing about the audio, and the next tick asks again.
        if (!this.destroyed && id === this.id) this.poll = setTimeout(step, POLL_MS);
        return;
      }
      if (this.destroyed || id !== this.id) return;
      await this.adopt(id, jobs);
    };
    this.poll = setTimeout(step, 0);
  }

  /**
   * Takes the document's active jobs as the truth. A job that has gone is asked about once, so a failure can say
   * why and a stop can be told apart from it; a chapter short of ready is read again when what is recording it
   * moved, or when the last job went.
   */
  private async adopt(id: string, jobs: Job[]) {
    const had = this.jobs;
    this.jobs = jobs;
    const covers = (j: Job) => j.chapter === this.chapter || j.chapter === null;
    let takeVoice = '';

    for (const old of had) {
      if (jobs.some((j) => j.id === old.id)) continue;
      try {
        const ended = await api.getJob(old.id);
        // Another book may have been opened while that was in the air, and its jobs are not this one's.
        if (this.destroyed || id !== this.id) return;
        if (ended.state === 'failed') {
          this.switchingTo = null;
          this.switchJob = '';
          this.error = ended.last_error || 'Narration failed. Try again.';
        }
        if (ended.state === 'done' && ended.fresh && covers(old)) takeVoice = ended.voice;
      } catch {
        // Gone from the record too: there is nothing left to say about it.
      }
    }
    // A fresh take is for the voice it was recorded in. If she has since chosen another voice, that switch
    // stays in charge; the committed take will be waiting the next time that voice is asked for.
    const takeCommitted = takeVoice !== '' && takeVoice === (this.switchingTo ?? this.voice);

    // The chapter on screen gains audio while a job covers it, and it may gain its last sentences as that job
    // goes. Read again only when something covering it actually moved: a chapter that is already whole, or that
    // nothing is recording, is not fetched once a second for nothing. A fresh take is deliberately left out
    // until it commits: mid-job the server still serves the old take, which would satisfy a voice switch and
    // hide the new audio.
    const moved =
      jobs.some((j) => !j.fresh && covers(j) && had.find((h) => h.id === j.id)?.done !== j.done) ||
      had.some((h) => !h.fresh && covers(h) && !jobs.some((j) => j.id === h.id));
    const takingOver = this.switchingTo !== null;
    if (takeCommitted) {
      // The take is committed: swap at the same word now rather than waiting for the old file to drain. Use the
      // take's own voice, so a pending switch to it is preserved rather than replaced by the voice playing.
      this.switchingTo = takeVoice;
      this.switchJob = '';
      await this.reloadTimeline();
    } else if (
      (moved || (takingOver && !jobs.some((j) => j.id === this.switchJob))) &&
      (!this.ready || takingOver)
    ) {
      // `ready` is the chapter in the voice now playing, so a switch still has to be read even when the chapter
      // is whole: without that the new voice never takes over and the switch waits forever (review, #91). A
      // takeover that failed to fetch is retried by the next poll because switchingTo stays set.
      await this.reloadTimeline();
    }

    if (this.jobs.length > 0 || this.switchingTo !== null) this.pollJobs();
  }

  /**
   * Reads the chapter on screen again, after something recorded more of it. A failure is not shown: this is
   * background work behind a chapter she can already read, the next tick asks again, and a banner saying the
   * box was unreachable because one poll in a burst failed is the kind of alarm #48 exists to remove.
   */
  private async reloadTimeline(): Promise<void> {
    const epoch = this.epoch;
    try {
      const timeline = await api.getTimeline(
        this.id,
        this.chapter,
        this.switchingTo ?? this.voice,
        // Asked for again if the chapter's text never arrived, so one failed request does not leave it blank.
        this.text === '',
      );
      if (this.destroyed || epoch !== this.epoch) return;
      this.apply(timeline, true);
    } catch {
      // Retried by the next poll.
    }
  }

  /** Asks the server what is narrating this document, once: the poll asks the same question on a timer. */
  private async refreshJobs() {
    const id = this.id;
    if (!id) return;
    try {
      const { jobs } = await api.activeJobs(id);
      if (this.destroyed || id !== this.id) return;
      await this.adopt(id, jobs);
    } catch {
      // Nothing to say: the transport simply will not know about a job it could not ask about, and the audio is
      // unaffected.
    }
  }

  /** A job just started or was just adopted: it leads the list at once, so the controls react before the poll. */
  private follow(job: Job) {
    this.jobs = [job, ...this.jobs.filter((j) => j.id !== job.id)];
    this.pollJobs();
  }

  /** Keeps the screen from dimming while audio plays. Best effort: not every browser has it. */
  private async holdAwake() {
    if (this.lock || this.destroyed || !('wakeLock' in navigator)) return;
    try {
      const lock = await navigator.wakeLock.request('screen');
      // Paused or left while the request was in flight, or another request won the race: give it straight
      // back, or it would be held with nothing tracking it and the screen would stay on while paused.
      if (this.audio.paused || this.destroyed || this.lock)
        return void lock.release().catch(() => {});
      this.lock = lock;
      lock.addEventListener('release', () => {
        if (this.lock === lock) this.lock = null;
      });
    } catch {
      // Refused (battery saver, no permission): the screen dims as usual.
    }
  }

  private releaseAwake() {
    const lock = this.lock;
    this.lock = null;
    void lock?.release().catch(() => {});
  }

  private onVisible = () => {
    if (document.visibilityState === 'visible' && !this.audio.paused) void this.holdAwake();
  };

  /** Where playback is in the chapter, across whatever part is playing. */
  private chapterMs(): number {
    return this.partStartMs + this.audio.currentTime * 1000;
  }

  private tick = () => {
    const ms = this.chapterMs();
    this.positionMs = ms;
    const i = wordAtTime(this.words, ms);
    if (i !== this.current) this.current = i;
    if (!this.audio.paused) this.frame = requestAnimationFrame(this.tick);
  };

  private save() {
    const w = this.words[this.current];
    if (!w || !this.id) return;
    const key = `${w[CHUNK]}:${w[INDEX]}`;
    if (key === this.lastSaved || key === this.linkedKey) return;
    this.lastSaved = key;
    // Progress is a convenience: a failed save must never interrupt the listener.
    api.saveProgress(this.id, w[CHUNK], w[INDEX]).catch(() => (this.lastSaved = ''));
  }
}

// One player for the tab. The reading route adopts it, so leaving the reader keeps the audio playing.
export const player = new Player();
