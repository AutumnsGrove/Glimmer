import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { afterFileEnds, drained, needsNewerFile, takesUpNow, type AtPlayback } from './audio.ts';

// A thirty minute file, a word into it.
const playing: AtPlayback = { ended: false, currentTime: 1, duration: 1800 };

describe('drained', () => {
  it('is false in the middle of a file that is still playing', () => {
    assert.equal(drained(playing), false);
  });

  it('is true once the element says it has ended', () => {
    assert.equal(drained({ ended: true, currentTime: 1800, duration: 1800 }), true);
  });

  it('is true just before the end, where some browsers have not fired ended yet', () => {
    assert.equal(drained({ ended: false, currentTime: 1799.9, duration: 1800 }), true);
  });

  it('is false while the length is unknown, which is not the end of anything', () => {
    assert.equal(drained({ ended: false, currentTime: 10, duration: Number.NaN }), false);
    assert.equal(drained({ ended: false, currentTime: 10, duration: Infinity }), false);
  });

  it('is false for a file of no length, which is silence rather than the end', () => {
    assert.equal(drained({ ended: false, currentTime: 0, duration: 0 }), false);
  });
});

describe('takesUpNow', () => {
  it('keeps the file playing when a newer one arrives, which is the whole point', () => {
    assert.equal(takesUpNow(playing, true, false), false);
  });

  it('takes the newer file once the one playing has run out', () => {
    const ended = { ended: true, currentTime: 1800, duration: 1800 };
    assert.equal(takesUpNow(ended, true, false), true);
  });

  it('takes it at once for a player with nothing playing', () => {
    assert.equal(takesUpNow(playing, false, false), true);
  });

  it('takes it at once for a voice she just asked for, even mid-sentence', () => {
    assert.equal(takesUpNow(playing, true, true), true);
  });
});

describe('afterFileEnds', () => {
  const ending = { part: 0, parts: 1, newer: false, ready: false, stopped: false };

  it('moves into the next part before anything else', () => {
    assert.equal(afterFileEnds({ ...ending, part: 0, parts: 3, newer: true }), 'part');
  });

  it('takes up what was recorded since the file was loaded, even when the chapter says it is ready', () => {
    // The regression: the poll that sees the job finish sets ready while the older file is still playing.
    assert.equal(afterFileEnds({ ...ending, newer: true, ready: true }), 'take-up');
  });

  it('waits for more audio when the chapter is a prefix and nothing newer is loaded', () => {
    assert.equal(afterFileEnds({ ...ending, ready: false }), 'wait');
  });

  it('carries on into the next chapter only when this file is the whole chapter', () => {
    assert.equal(afterFileEnds({ ...ending, ready: true }), 'next-chapter');
  });

  it('asks for nothing after a stop, whatever the chapter looked like when the file ran out', () => {
    // The regression this guards: a stop left the audio playing, the file ran out, and `wait` or
    // `next-chapter` started a fresh job seconds later, which is the spending a stop exists to prevent.
    for (const rest of [
      {},
      { newer: true, ready: true },
      { parts: 3, part: 0, newer: true },
      { ready: true },
    ]) {
      assert.equal(afterFileEnds({ ...ending, ...rest, stopped: true }), 'stopped');
    }
  });
});

describe('needsNewerFile', () => {
  it('is false when there is no newer file to take up', () => {
    assert.equal(needsNewerFile(900_000, 0, 600, false), false);
  });

  it('is false for a position the loaded file reaches', () => {
    assert.equal(needsNewerFile(500_000, 0, 600, true), false);
  });

  it('is true past the end of the loaded file, which is where a tap on new audio lands', () => {
    assert.equal(needsNewerFile(660_000, 0, 600, true), true);
  });

  it('counts where the file starts in a chapter made of parts', () => {
    assert.equal(needsNewerFile(1_300_000, 1_200_000, 600, true), false);
    assert.equal(needsNewerFile(1_900_000, 1_200_000, 600, true), true);
  });

  it('is false while the file length is unknown', () => {
    assert.equal(needsNewerFile(900_000, 0, Number.NaN, true), false);
  });
});
