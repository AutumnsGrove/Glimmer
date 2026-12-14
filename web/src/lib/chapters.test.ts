import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { ChapterNarration } from './api.ts';
import {
  bookTotals,
  chapterComplete,
  chapterFrom,
  chapterCost,
  chapterState,
  chapterTitle,
  hasUnnarrated,
  leftToRecord,
  nextChapter,
} from './chapters.ts';

const n = (chunks: number, narrated: number): ChapterNarration => ({
  idx: 0,
  chunks,
  narrated,
  duration_ms: 0,
  spent_micro_usd: 0,
});

describe('chapterTitle', () => {
  it('uses the title, and numbers a chapter that has none', () => {
    assert.equal(chapterTitle({ idx: 2, title: ' Loomings ' }), 'Loomings');
    assert.equal(chapterTitle({ idx: 2, title: '  ' }), 'Chapter 3');
  });
});

describe('chapterState', () => {
  it('says reading for the chapter on screen whatever else is true of it', () => {
    assert.equal(chapterState(1, 1, n(4, 4)), 'reading');
  });

  it('tells recorded, partly recorded and not recorded apart', () => {
    assert.equal(chapterState(0, 1, n(4, 4)), 'narrated');
    assert.equal(chapterState(0, 1, n(4, 2)), 'part');
    assert.equal(chapterState(0, 1, n(4, 0)), 'none');
  });

  it('is not narrated while the list is unknown or the chapter is empty', () => {
    assert.equal(chapterState(0, 1, undefined), 'none');
    assert.equal(chapterState(0, 1, n(0, 0)), 'none');
  });
});

describe('the rest of the book', () => {
  it('finds whether anything is left to record, ignoring empty chapters', () => {
    assert.equal(hasUnnarrated([n(4, 4), n(0, 0)]), false);
    assert.equal(hasUnnarrated([n(4, 4), n(3, 1)]), true);
    assert.equal(hasUnnarrated([]), false);
  });

  it('counts only what is missing, so the confirm says what she is agreeing to', () => {
    assert.deepEqual(leftToRecord([n(4, 4), n(3, 1), n(0, 0), n(2, 0)]), {
      chapters: 2,
      sentences: 4,
    });
    assert.deepEqual(leftToRecord([n(4, 4)]), { chapters: 0, sentences: 0 });
    assert.deepEqual(leftToRecord([]), { chapters: 0, sentences: 0 });
  });

  it('knows the end of the book', () => {
    assert.equal(nextChapter(3, 0), 1);
    assert.equal(nextChapter(3, 2), null);
  });
});

describe('chapterCost', () => {
  it('says nothing for a chapter a box narrated', () => {
    assert.equal(chapterCost(n(4, 4)), '');
    assert.equal(chapterCost(undefined), '');
  });

  it('says what the provider charged, for the chapter that was paid for', () => {
    assert.equal(chapterCost({ ...n(4, 4), spent_micro_usd: 80_000 }), 'Paid $0.08');
  });
});

describe('the book tab', () => {
  const withLength = (duration_ms: number, spent_micro_usd = 0): ChapterNarration => ({
    idx: 0,
    chunks: 2,
    narrated: 2,
    duration_ms,
    spent_micro_usd,
  });

  it('adds up the audio and what the paid voice charged, so the tab does not invent either', () => {
    assert.deepEqual(
      bookTotals([withLength(60_000, 30_000), withLength(90_000), withLength(0, 5_000)]),
      {
        durationMs: 150_000,
        spentMicroUSD: 35_000,
      },
    );
    assert.deepEqual(bookTotals([]), { durationMs: 0, spentMicroUSD: 0 });
  });

  it('knows a chapter with nothing left to record from one that was never started', () => {
    assert.equal(chapterComplete(n(4, 4)), true);
    assert.equal(chapterComplete(n(4, 3)), false);
    assert.equal(chapterComplete(n(0, 0)), false);
    // A chapter the document does not have, which is what a stale index looks up.
    assert.equal(chapterComplete(undefined), false);
  });
});

describe('a link that names a chapter', () => {
  it('reads the index a reader URL carries, and nothing else', () => {
    assert.equal(chapterFrom('3'), 3);
    assert.equal(chapterFrom(' 4 '), 4);
    assert.equal(chapterFrom('0'), 0);
  });

  it('says no to what is not a chapter, so the saved position is used instead', () => {
    for (const value of [null, '', '   ', 'abc', '-1', '2.5', 'NaN', 'Infinity']) {
      assert.equal(chapterFrom(value), null, `${JSON.stringify(value)} should not name a chapter`);
    }
  });
});
