import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { drained, takesUpNow, type AtPlayback } from './audio.ts';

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
