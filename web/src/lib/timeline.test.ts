import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  byteToIndex,
  firstWordOfChunk,
  partAt,
  partStart,
  resumeAfterLoad,
  wordAtOffset,
  wordAtPosition,
  wordAtTime,
  type Word,
} from './timeline.ts';

// "Call me." then a gap (the silence between sentences) then "Go on."
const words: Word[] = [
  [0, 4, 0, 300, 0, 0],
  [5, 8, 300, 500, 0, 1],
  [10, 12, 900, 1100, 1, 0],
  [13, 15, 1100, 1400, 1, 1],
];

describe('wordAtTime', () => {
  it('is -1 before the first word and when there are no words', () => {
    assert.equal(wordAtTime(words, -1), -1);
    assert.equal(wordAtTime([], 500), -1);
    const late: Word[] = [[0, 4, 200, 400, 0, 0]];
    assert.equal(wordAtTime(late, 100), -1);
  });

  it('lands on a word at its start, inside it, and one millisecond before the next', () => {
    assert.equal(wordAtTime(words, 0), 0);
    assert.equal(wordAtTime(words, 150), 0);
    assert.equal(wordAtTime(words, 299), 0);
    assert.equal(wordAtTime(words, 300), 1);
  });

  it('holds the last word through the gap between sentences', () => {
    assert.equal(wordAtTime(words, 501), 1);
    assert.equal(wordAtTime(words, 899), 1);
    assert.equal(wordAtTime(words, 900), 2);
  });

  it('stays on the last word after the timeline ends, as when the audio outruns a prefix', () => {
    assert.equal(wordAtTime(words, 1400), 3);
    assert.equal(wordAtTime(words, 60_000), 3);
  });
});

describe('wordAtOffset', () => {
  it('finds the word under a tap', () => {
    assert.equal(wordAtOffset(words, 0), 0);
    assert.equal(wordAtOffset(words, 3), 0);
    assert.equal(wordAtOffset(words, 5), 1);
    assert.equal(wordAtOffset(words, 13), 3);
  });

  it('gives a tap on the space or punctuation after a word to that word', () => {
    assert.equal(wordAtOffset(words, 4), 0);
    assert.equal(wordAtOffset(words, 9), 1);
  });

  it('clamps a tap before the first word and after the last', () => {
    const later: Word[] = [[7, 9, 0, 100, 0, 0]];
    assert.equal(wordAtOffset(later, 2), 0);
    assert.equal(wordAtOffset(words, 999), 3);
    assert.equal(wordAtOffset([], 3), -1);
  });
});

describe('wordAtPosition', () => {
  it('finds a stored sentence and place', () => {
    assert.equal(wordAtPosition(words, 0, 0), 0);
    assert.equal(wordAtPosition(words, 1, 0), 2);
    assert.equal(wordAtPosition(words, 1, 1), 3);
  });

  it('is -1 for a position that is not narrated yet', () => {
    assert.equal(wordAtPosition(words, 2, 0), -1);
    assert.equal(wordAtPosition(words, 0, 7), -1);
    assert.equal(wordAtPosition([], 0, 0), -1);
  });
});

describe('byteToIndex', () => {
  it('is the identity for ASCII', () => {
    const t = byteToIndex('hello');
    assert.deepEqual([...t], [0, 1, 2, 3, 4, 5]);
  });

  it('skips the extra bytes of a multi-byte character', () => {
    // "é" is two bytes, "—" is three, "😀" is four bytes and two UTF-16 units.
    const text = 'aé—😀b';
    const t = byteToIndex(text);
    const bytes = new TextEncoder().encode(text).length;
    assert.equal(t.length, bytes + 1);
    assert.equal(t[0], 0); // a
    assert.equal(t[1], 1); // é, first byte
    assert.equal(t[2], 1); // é, second byte
    assert.equal(t[3], 2); // —
    assert.equal(t[5], 2);
    assert.equal(t[6], 3); // 😀 starts at UTF-16 index 3
    assert.equal(t[9], 3);
    assert.equal(t[10], 5); // b follows the surrogate pair
    assert.equal(t[bytes], text.length);
  });

  it('slices the text exactly where the API said, on non-ASCII input', () => {
    const text = 'Café “quoted” déjà vu';
    const enc = new TextEncoder();
    const t = byteToIndex(text);
    const needle = 'déjà';
    const start = enc.encode(text.slice(0, text.indexOf(needle))).length;
    const end = start + enc.encode(needle).length;
    assert.equal(text.slice(t[start], t[end]), needle);
  });

  it('handles an empty text', () => {
    assert.deepEqual([...byteToIndex('')], [0]);
  });
});

describe('firstWordOfChunk', () => {
  it('finds where a sentence starts', () => {
    assert.equal(firstWordOfChunk(words, 0), 0);
    assert.equal(firstWordOfChunk(words, 1), 2);
  });

  it('is -1 past the end of a prefix, before the start, and for no words', () => {
    assert.equal(firstWordOfChunk(words, 2), -1);
    assert.equal(firstWordOfChunk(words, -1), -1);
    assert.equal(firstWordOfChunk([], 0), -1);
  });
});

describe('a chapter recorded in parts', () => {
  const parts = [
    { audio: '/audio/rendition/a', duration_ms: 1000 },
    { audio: '/audio/rendition/b', duration_ms: 2000 },
    { audio: '/audio/rendition/c', duration_ms: 500 },
  ];

  it('finds the part a chapter position is in, boundaries belonging to the next part', () => {
    assert.equal(partAt(parts, 0), 0);
    assert.equal(partAt(parts, 999), 0);
    assert.equal(partAt(parts, 1000), 1);
    assert.equal(partAt(parts, 2999), 1);
    assert.equal(partAt(parts, 3000), 2);
    assert.equal(partAt(parts, 9999), 2);
  });

  it('says where each part begins on the chapter clock', () => {
    assert.equal(partStart(parts, 0), 0);
    assert.equal(partStart(parts, 1), 1000);
    assert.equal(partStart(parts, 2), 3000);
    assert.equal(partStart(parts, 9), 3500);
  });

  it('has no part to find in an empty chapter, and never returns a negative index', () => {
    assert.equal(partAt([], 0), 0);
    assert.equal(partAt([], 5000), 0);
    assert.equal(partStart([], 0), 0);
  });
});

describe('resuming after a new file loads', () => {
  const idle = { playing: false, waiting: false, playWhenReady: false };

  it('does not start playback just because a poll offered a longer timeline', () => {
    // The case that broke: she pauses, a poll delivers more audio, and autoplay alone resumed it.
    assert.equal(resumeAfterLoad(idle, true), false);
  });

  it('carries on when something asked for playback, or when audio was already running', () => {
    assert.equal(resumeAfterLoad({ ...idle, playWhenReady: true }, true), true);
    assert.equal(resumeAfterLoad({ ...idle, playing: true }, false), true);
    assert.equal(resumeAfterLoad({ ...idle, waiting: true }, false), true);
  });

  it('carries on when the file ended and the player was told it had more', () => {
    // The end of a file fires `pause` before `ended`, so `playing` is false by the time the newer file is
    // loaded: `playWhenReady` is the one that says she was listening (player.svelte.ts, the `take-up` case).
    assert.equal(
      resumeAfterLoad({ playing: false, waiting: false, playWhenReady: true }, true),
      true,
    );
  });

  it('never starts a seek or a swap into a paused player', () => {
    assert.equal(resumeAfterLoad(idle, false), false);
    assert.equal(resumeAfterLoad({ ...idle, playing: true }, false), true);
  });
});
