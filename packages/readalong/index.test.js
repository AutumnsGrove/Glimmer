import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
  boxesForRange,
  createReadAlong,
  elapsedForPart,
  formatClock,
  partStartMs,
  totalDurationMs,
  wordIndexAt,
} from './index.js';

const WORDS = [
  [0, 2, 0, 200],
  [3, 7, 200, 400],
  [8, 11, 500, 700],
];

function rect(left, top, width, height) {
  return {
    left,
    top,
    width,
    height,
    right: left + width,
    bottom: top + height,
    x: left,
    y: top,
    toJSON: () => ({}),
  };
}

// A duck-typed audio element: it records the calls the controller makes and
// dispatches the same events a real element would.
class FakeAudio {
  constructor() {
    this.src = '';
    this.currentTime = 0;
    this.playing = false;
    this.refuse = false;
    this.loads = 0;
    this.plays = 0;
    this.pauses = 0;
    this.listeners = new Map();
  }

  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }

  removeEventListener(type, fn) {
    const list = this.listeners.get(type) || [];
    this.listeners.set(
      type,
      list.filter((other) => other !== fn),
    );
  }

  dispatch(type) {
    for (const fn of [...(this.listeners.get(type) || [])]) fn({ type });
  }

  getAttribute(name) {
    return name === 'src' ? this.src || null : null;
  }

  removeAttribute(name) {
    if (name === 'src') this.src = '';
  }

  load() {
    this.loads++;
    this.currentTime = 0;
  }

  play() {
    this.plays++;
    if (this.refuse) return Promise.reject(new Error('NotAllowedError'));
    this.playing = true;
    this.dispatch('play');
    return Promise.resolve();
  }

  pause() {
    this.pauses++;
    if (!this.playing) return;
    this.playing = false;
    this.dispatch('pause');
  }
}

// A manual frame clock so ticking is deterministic in a test.
function frames() {
  let nextId = 0;
  const queue = new Map();
  return {
    request(callback) {
      const id = ++nextId;
      queue.set(id, callback);
      return id;
    },
    cancel(id) {
      queue.delete(id);
    },
    step() {
      const current = [...queue.entries()];
      queue.clear();
      for (const [, callback] of current) callback();
    },
    pending() {
      return queue.size;
    },
  };
}

function harness(timeline) {
  const audio = new FakeAudio();
  const clock = frames();
  const events = { words: [], times: [], states: [], parts: [] };
  const player = createReadAlong({
    audio,
    requestFrame: clock.request,
    cancelFrame: clock.cancel,
    onWord: (word, index) => events.words.push([word ? [...word] : null, index]),
    onTime: (ms) => events.times.push(ms),
    onState: (state) => events.states.push(state),
    onPart: (index) => events.parts.push(index),
  });
  if (timeline) player.load(timeline);
  return { audio, clock, events, player };
}

const TIMELINE = {
  parts: [
    { audio: '/api/items/1/listen/audio?part=0', durationMs: 400 },
    { audio: '/api/items/1/listen/audio?part=1', durationMs: 600 },
  ],
  words: [
    [0, 2, 0, 200],
    [3, 7, 200, 400],
    [8, 11, 400, 600],
    [12, 15, 600, 800],
  ],
  durationMs: 1000,
};

describe('wordIndexAt', () => {
  it('returns -1 when there are no words', () => {
    assert.equal(wordIndexAt([], 0), -1);
  });

  it('picks the word being spoken, including at boundaries', () => {
    assert.equal(wordIndexAt(WORDS, 0), 0);
    assert.equal(wordIndexAt(WORDS, 199), 0);
    assert.equal(wordIndexAt(WORDS, 200), 1);
    assert.equal(wordIndexAt(WORDS, 399), 1);
    assert.equal(wordIndexAt(WORDS, 500), 2);
    assert.equal(wordIndexAt(WORDS, 700), 2);
  });

  it('keeps the previous word lit in a gap between words', () => {
    assert.equal(wordIndexAt(WORDS, 450), 1);
  });

  it('stays on the last word after the end and the first before the start', () => {
    assert.equal(wordIndexAt(WORDS, -50), 0);
    assert.equal(wordIndexAt(WORDS, 99999), 2);
  });

  it('finds the right word in a long timeline', () => {
    const long = Array.from({ length: 500 }, (_, i) => [i * 2, i * 2 + 2, i * 100, i * 100 + 100]);
    assert.equal(wordIndexAt(long, 0), 0);
    assert.equal(wordIndexAt(long, 25_050), 250);
    assert.equal(wordIndexAt(long, 49_999), 499);
  });
});

describe('the clock and its parts', () => {
  const parts = [
    { audio: '/a', durationMs: 400 },
    { audio: '/b', durationMs: 600 },
    { audio: '/c', durationMs: 500 },
  ];

  it('formats milliseconds as m:ss and never negative', () => {
    assert.equal(formatClock(0), '0:00');
    assert.equal(formatClock(999), '0:00');
    assert.equal(formatClock(1000), '0:01');
    assert.equal(formatClock(12_000), '0:12');
    assert.equal(formatClock(123_000), '2:03');
    assert.equal(formatClock(-5), '0:00');
    assert.equal(formatClock(Number.NaN), '0:00');
  });

  it('adds up part lengths and places each part on the same clock', () => {
    assert.equal(partStartMs(parts, 0), 0);
    assert.equal(partStartMs(parts, 1), 400);
    assert.equal(partStartMs(parts, 2), 1000);
    assert.equal(partStartMs(parts, 3), 1500);
    assert.equal(totalDurationMs(parts), 1500);
    assert.equal(totalDurationMs([], 2600), 2600);
    assert.equal(elapsedForPart(parts, 1, 250), 650);
    assert.equal(elapsedForPart(parts, 2, 100), 1100);
    assert.equal(elapsedForPart(parts, 0, -10), 0);
  });
});

describe('boxesForRange', () => {
  const wrapper = { getBoundingClientRect: () => rect(10, 20, 500, 400) };

  it('positions each word rectangle inside the wrapper', () => {
    const range = { getClientRects: () => [rect(60, 100, 30, 18), rect(10, 120, 24, 18)] };
    assert.deepEqual(boxesForRange(range, wrapper), [
      { left: 50, top: 80, width: 30, height: 18 },
      { left: 0, top: 100, width: 24, height: 18 },
    ]);
  });

  it('drops rectangles with no area so an unlaid-out word paints nothing', () => {
    const range = { getClientRects: () => [rect(0, 0, 0, 0), rect(60, 100, 30, 18)] };
    assert.deepEqual(boxesForRange(range, wrapper), [{ left: 50, top: 80, width: 30, height: 18 }]);
  });

  it('falls back to getBoundingClientRect when getClientRects is missing', () => {
    const range = { getBoundingClientRect: () => rect(60, 100, 30, 18) };
    assert.deepEqual(boxesForRange(range, wrapper), [{ left: 50, top: 80, width: 30, height: 18 }]);
  });
});

describe('createReadAlong', () => {
  it('loads a timeline paused, with the clock at zero and no word lit', () => {
    const { audio, player, events } = harness();
    player.load(TIMELINE);
    assert.equal(player.state, 'idle');
    assert.equal(player.partIndex, 0);
    assert.equal(player.elapsedMs, 0);
    assert.equal(player.durationMs, 1000);
    assert.equal(player.words.length, 4);
    assert.equal(audio.src, '');
    assert.deepEqual(events.words, [[null, -1]]);
    assert.deepEqual(events.times, [0]);
    assert.deepEqual(events.parts, [0]);
  });

  it('plays the first part, ticks the clock and reports the active word', async () => {
    const { audio, clock, player, events } = harness(TIMELINE);
    assert.equal(await player.play(), true);
    assert.equal(audio.src, TIMELINE.parts[0].audio);
    assert.equal(player.state, 'playing');
    assert.deepEqual(events.words.at(-1), [TIMELINE.words[0], 0]);

    audio.currentTime = 0.25;
    clock.step();
    assert.equal(player.elapsedMs, 250);
    assert.deepEqual(events.words.at(-1), [TIMELINE.words[1], 1]);
    assert.equal(events.times.at(-1), 250);

    // The same word on the next frame does not fire onWord again.
    const wordsBefore = events.words.length;
    audio.currentTime = 0.3;
    clock.step();
    assert.equal(events.words.length, wordsBefore);
    assert.equal(player.elapsedMs, 300);
  });

  it('pauses at the current word and resumes without restarting the part', async () => {
    const { audio, clock, player, events } = harness(TIMELINE);
    await player.play();
    audio.currentTime = 0.25;
    clock.step();
    player.pause();
    assert.equal(player.state, 'paused');
    assert.equal(clock.pending(), 0);
    assert.equal(events.words.at(-1)[1], 1);

    const playsBefore = audio.plays;
    assert.equal(await player.toggle(), true);
    assert.equal(player.state, 'playing');
    assert.equal(audio.plays, playsBefore + 1);
    assert.equal(audio.src, TIMELINE.parts[0].audio);
  });

  it('advances to the next part on ended, on the same clock', async () => {
    const { audio, clock, player, events } = harness(TIMELINE);
    await player.play();
    audio.currentTime = 0.39;
    clock.step();
    assert.equal(player.elapsedMs, 390);

    audio.dispatch('ended');
    await Promise.resolve();
    assert.equal(player.partIndex, 1);
    assert.equal(audio.src, TIMELINE.parts[1].audio);
    assert.equal(player.state, 'playing');
    assert.deepEqual(events.parts.slice(-2), [0, 1]);
    assert.equal(events.words.at(-1)[1], 2);

    audio.currentTime = 0.5;
    clock.step();
    assert.equal(player.elapsedMs, 900);
    assert.equal(events.words.at(-1)[1], 3);
  });

  it('ends after the last part and starts over from the top when played again', async () => {
    const { audio, player, events } = harness(TIMELINE);
    await player.play();
    audio.dispatch('ended'); // now on part 1
    await Promise.resolve();
    audio.dispatch('ended');
    assert.equal(player.state, 'ended');
    assert.equal(player.elapsedMs, 1000);
    assert.deepEqual(events.words.at(-1), [TIMELINE.words[3], 3]);

    assert.equal(await player.play(), true);
    assert.equal(player.partIndex, 0);
    assert.equal(audio.src, TIMELINE.parts[0].audio);
  });

  it('reports paused rather than throwing when autoplay is refused', async () => {
    const { audio, player, events } = harness(TIMELINE);
    audio.refuse = true;
    assert.equal(await player.play(), false);
    assert.equal(player.state, 'paused');
    assert.equal(events.states.at(-1), 'paused');
  });

  it('stops back to idle, clears the audio and the word, and reports it', async () => {
    const { audio, player, events } = harness(TIMELINE);
    await player.play();
    audio.dispatch('ended');
    await Promise.resolve();
    player.stop();
    assert.equal(player.state, 'idle');
    assert.equal(player.partIndex, 0);
    assert.equal(player.elapsedMs, 0);
    assert.equal(audio.src, '');
    assert.deepEqual(events.words.at(-1), [null, -1]);
    assert.equal(events.times.at(-1), 0);
    // The pause event from stopping did not report a paused state on the way.
    assert.equal(events.states.includes('paused'), false);
    assert.equal(events.states.at(-1), 'idle');
  });

  it('reports an audio error only when a source was set', () => {
    const { audio, player, events } = harness(TIMELINE);
    audio.dispatch('error');
    assert.equal(player.state, 'idle');
    assert.equal(events.states.length, 0);

    audio.src = TIMELINE.parts[0].audio;
    audio.dispatch('error');
    assert.equal(player.state, 'error');
    assert.equal(events.states.at(-1), 'error');
  });

  it('goes inert after destroy', async () => {
    const { audio, player, events } = harness(TIMELINE);
    await player.play();
    player.destroy();
    const counts = {
      words: events.words.length,
      times: events.times.length,
      states: events.states.length,
    };
    audio.dispatch('ended');
    audio.dispatch('pause');
    player.stop();
    player.load(TIMELINE);
    assert.equal(await player.play(), false);
    assert.equal(events.words.length, counts.words);
    assert.equal(events.times.length, counts.times);
    assert.equal(events.states.length, counts.states);
  });
});
