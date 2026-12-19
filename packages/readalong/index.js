// @autumnsgrove/readalong — the host-owned read-along client shared by hosts that play Glimmer
// narration (Harbor, the notebook app, Polaris).
//
// The host keeps its own reader, its own text normalisation and its own DOM source map, and asks
// Glimmer for narration through its own backend (so Glimmer's address and bearer token never reach
// the browser). This package carries the parts that are the same in every host:
//
//   - the clock math over a timeline of words and parts;
//   - an audio controller that plays one part or several on one clock and calls back with the
//     active word;
//   - the rectangles for the moving word, so the host can paint them as a sibling overlay layer
//     without rewriting its reader DOM.
//
// Word offsets are code point indices into the host's reader text, and milliseconds into the
// narration. Glimmer's own timeline speaks UTF-8 bytes; the host's server converts them once, the
// way Harbor does (Glimmer PLAN D59/D60).

/**
 * The index of the word being spoken at ms on the narration's clock, or -1 when there are no words.
 * During a pause between words the previous word stays lit until the next one starts; after the
 * last word it stays on the last word.
 *
 * @param {readonly (readonly number[])[]} words
 * @param {number} ms
 * @returns {number}
 */
export function wordIndexAt(words, ms) {
  if (!words || words.length === 0) return -1;
  if (ms <= words[0][2]) return 0;
  let low = 0;
  let high = words.length - 1;
  while (low < high) {
    const mid = Math.ceil((low + high) / 2);
    if (words[mid][2] <= ms) low = mid;
    else high = mid - 1;
  }
  return low;
}

/**
 * The narration time at which a part starts, from the lengths of the parts before it.
 *
 * @param {readonly {durationMs: number}[]} parts
 * @param {number} index
 * @returns {number}
 */
export function partStartMs(parts, index) {
  let total = 0;
  for (let i = 0; i < index && i < parts.length; i++) total += parts[i].durationMs || 0;
  return total;
}

/**
 * The narration's whole length from its parts, or the fallback when there are none.
 *
 * @param {readonly {durationMs: number}[]} parts
 * @param {number} [fallback]
 * @returns {number}
 */
export function totalDurationMs(parts, fallback = 0) {
  if (!parts || parts.length === 0) return fallback || 0;
  return parts.reduce((sum, part) => sum + (part.durationMs || 0), 0);
}

/**
 * The narration clock for the current part: earlier parts plus this part's own time.
 *
 * @param {readonly {durationMs: number}[]} parts
 * @param {number} index
 * @param {number} partTimeMs
 * @returns {number}
 */
export function elapsedForPart(parts, index, partTimeMs) {
  return partStartMs(parts, index) + Math.max(0, partTimeMs || 0);
}

/**
 * m:ss, the way a player shows audio time. Negative or non-finite becomes 0:00.
 *
 * @param {number} ms
 * @returns {string}
 */
export function formatClock(ms) {
  if (!Number.isFinite(ms) || ms < 0) ms = 0;
  const whole = Math.floor(ms / 1000);
  const minutes = Math.floor(whole / 60);
  const seconds = whole % 60;
  return `${minutes}:${String(seconds).padStart(2, '0')}`;
}

/**
 * The rectangles for a word's DOM range, positioned inside wrapper. A word that wraps onto a
 * second line has two; ranges without layout (display:none, jsdom) produce none.
 *
 * @param {Range} range
 * @param {Element} wrapper
 * @returns {{left: number, top: number, width: number, height: number}[]}
 */
export function boxesForRange(range, wrapper) {
  const wrap = wrapper.getBoundingClientRect();
  const rects =
    typeof range.getClientRects === 'function' ? range.getClientRects() : [range.getBoundingClientRect()];
  const out = [];
  for (const rect of Array.from(rects)) {
    if (!rect || rect.width <= 0 || rect.height <= 0) continue;
    out.push({
      left: rect.left - wrap.left,
      top: rect.top - wrap.top,
      width: rect.width,
      height: rect.height,
    });
  }
  return out;
}

/**
 * Replaces the boxes inside a host-owned overlay layer with the given rectangles. The layer is a
 * sibling of the reader DOM, never the reader itself, and the boxes are positioned with CSSOM
 * properties so they need no inline markup.
 *
 * @param {HTMLElement} layer
 * @param {readonly {left: number, top: number, width: number, height: number}[]} boxes
 * @param {string} [boxClassName]
 */
export function fillWordBoxes(layer, boxes, boxClassName = 'readalong-word-box') {
  const doc = layer.ownerDocument || globalThis.document;
  if (!doc) return;
  const nodes = boxes.map((box) => {
    const span = doc.createElement('span');
    span.className = boxClassName;
    span.style.position = 'absolute';
    span.style.left = `${box.left}px`;
    span.style.top = `${box.top}px`;
    span.style.width = `${box.width}px`;
    span.style.height = `${box.height}px`;
    return span;
  });
  layer.replaceChildren(...nodes);
}

/**
 * Creates the audio controller for one reader's listen session. The host owns the `<audio>`
 * element and its own UI; the controller owns the parts, the clock, the current word and the
 * playback state, and tells the host about each through callbacks.
 *
 * @param {{
 *   audio: HTMLAudioElement,
 *   onWord?: (word: readonly number[] | null, index: number) => void,
 *   onTime?: (elapsedMs: number) => void,
 *   onState?: (state: 'idle' | 'playing' | 'paused' | 'ended' | 'error') => void,
 *   onPart?: (index: number) => void,
 *   requestFrame?: (callback: () => void) => number,
 *   cancelFrame?: (id: number) => void,
 * }} options
 */
export function createReadAlong(options) {
  const { audio, onWord, onTime, onState, onPart } = options;
  if (!audio) throw new Error('readalong: an audio element is required');

  const requestFrame =
    options.requestFrame ||
    ((callback) =>
      typeof requestAnimationFrame === 'function'
        ? requestAnimationFrame(callback)
        : setTimeout(() => callback(), 100));
  const cancelFrame =
    options.cancelFrame ||
    ((id) => {
      if (typeof cancelAnimationFrame === 'function') cancelAnimationFrame(id);
      else clearTimeout(id);
    });

  let parts = [];
  let words = [];
  let durationMs = 0;
  let partIndex = 0;
  let elapsedMs = 0;
  let wordIndex = -1;
  let state = 'idle';
  let frameId = null;
  let destroyed = false;

  const hasSrc = () =>
    typeof audio.getAttribute === 'function' ? Boolean(audio.getAttribute('src')) : Boolean(audio.src);

  const clearSrc = () => {
    if (typeof audio.removeAttribute === 'function') audio.removeAttribute('src');
    else audio.src = '';
    if (typeof audio.load === 'function') audio.load();
  };

  const emitState = (next) => {
    if (state === next) return;
    state = next;
    if (!destroyed) onState?.(state);
  };

  const setElapsed = (ms) => {
    elapsedMs = ms;
    if (!destroyed) onTime?.(elapsedMs);
  };

  const emitWord = (force = false) => {
    const index = wordIndexAt(words, elapsedMs);
    if (!force && index === wordIndex) return;
    wordIndex = index;
    if (!destroyed) onWord?.(index < 0 ? null : words[index], index);
  };

  const clearWord = () => {
    wordIndex = -1;
    if (!destroyed) onWord?.(null, -1);
  };

  const syncTime = () => {
    const partTime = Math.round((Number(audio.currentTime) || 0) * 1000);
    setElapsed(elapsedForPart(parts, partIndex, partTime));
    emitWord();
  };

  const stopTicking = () => {
    if (frameId !== null) {
      cancelFrame(frameId);
      frameId = null;
    }
  };

  const tick = () => {
    frameId = null;
    if (destroyed || state !== 'playing') return;
    syncTime();
    frameId = requestFrame(tick);
  };

  const startTicking = () => {
    if (frameId !== null) return;
    frameId = requestFrame(tick);
  };

  const onPlay = () => {
    if (destroyed) return;
    emitState('playing');
    syncTime();
    startTicking();
  };

  const onPause = () => {
    if (destroyed || state !== 'playing') return;
    stopTicking();
    emitState('paused');
    syncTime();
  };

  const onEnded = () => {
    if (destroyed) return;
    stopTicking();
    if (partIndex + 1 < parts.length) {
      beginPart(partIndex + 1, true);
      return;
    }
    setElapsed(totalDurationMs(parts, durationMs));
    emitWord(true);
    emitState('ended');
  };

  const onError = () => {
    if (destroyed || !hasSrc()) return;
    stopTicking();
    emitState('error');
  };

  audio.addEventListener('play', onPlay);
  audio.addEventListener('pause', onPause);
  audio.addEventListener('ended', onEnded);
  audio.addEventListener('error', onError);

  function beginPart(index, autoplay) {
    const part = parts[index];
    if (!part) return false;
    partIndex = index;
    setElapsed(partStartMs(parts, index));
    audio.src = part.audio;
    if (typeof audio.load === 'function') audio.load();
    if (!destroyed) onPart?.(partIndex);
    if (autoplay) void play();
    return true;
  }

  async function play() {
    if (destroyed || parts.length === 0) return false;
    if (state === 'ended') {
      beginPart(0, false);
    } else if (!hasSrc() || partIndex >= parts.length) {
      beginPart(partIndex, false);
    }
    try {
      await audio.play();
      return true;
    } catch {
      // Autoplay was refused, or playback could not start; the host's Play button is the way in.
      emitState('paused');
      return false;
    }
  }

  function pause() {
    if (destroyed) return;
    if (typeof audio.pause === 'function') audio.pause();
  }

  function stop() {
    stopTicking();
    const changed = state !== 'idle';
    // Set the state before pausing so the pause event does not report a paused
    // state on the way to idle.
    state = 'idle';
    if (typeof audio.pause === 'function') audio.pause();
    clearSrc();
    partIndex = 0;
    clearWord();
    setElapsed(0);
    if (!destroyed) onPart?.(0);
    if (changed && !destroyed) onState?.('idle');
  }

  function load(timeline) {
    stopTicking();
    const changed = state !== 'idle';
    state = 'idle';
    if (hasSrc() && typeof audio.pause === 'function') audio.pause();
    parts = (timeline?.parts || []).map((part) => ({
      audio: String(part.audio),
      durationMs: Number(part.durationMs) || 0,
    }));
    words = (timeline?.words || []).map((word) => [word[0], word[1], word[2], word[3]]);
    durationMs = Number(timeline?.durationMs) || totalDurationMs(parts);
    partIndex = 0;
    clearSrc();
    clearWord();
    setElapsed(0);
    if (!destroyed) onPart?.(0);
    if (changed && !destroyed) onState?.('idle');
  }

  return {
    load,
    play,
    pause,
    stop,
    syncTime,
    toggle() {
      return state === 'playing' ? (pause(), Promise.resolve(true)) : play();
    },
    destroy() {
      if (destroyed) return;
      stopTicking();
      destroyed = true;
      audio.removeEventListener('play', onPlay);
      audio.removeEventListener('pause', onPause);
      audio.removeEventListener('ended', onEnded);
      audio.removeEventListener('error', onError);
      if (typeof audio.pause === 'function') audio.pause();
      clearSrc();
    },
    get state() {
      return state;
    },
    get partIndex() {
      return partIndex;
    },
    get elapsedMs() {
      return elapsedMs;
    },
    get durationMs() {
      return parts.length > 0 ? totalDurationMs(parts) : durationMs;
    },
    get words() {
      return words;
    },
    get parts() {
      return parts;
    },
    get wordIndex() {
      return wordIndex;
    },
  };
}
