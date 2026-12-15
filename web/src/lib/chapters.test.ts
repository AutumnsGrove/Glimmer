import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { ChapterNarration } from './api.ts';
import {
  bookTotals,
  chapterComplete,
  addressFor,
  chapterFrom,
  placeFrom,
  chapterCost,
  chapterState,
  chapterTitle,
  hasUnnarrated,
  jobCover,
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

describe('jobCover', () => {
  it('names a fresh take differently from a normal chapter job', () => {
    assert.equal(jobCover({ chapter: null, fresh: false }), 'The whole book');
    assert.equal(jobCover({ chapter: 2, fresh: false }), 'Chapter 3');
    assert.equal(jobCover({ chapter: 0, fresh: true }), 'New take of chapter 1');
    assert.equal(jobCover({ chapter: null, fresh: true }), 'New take of the whole book');
  });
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

describe('a link that names a sentence', () => {
  it('reads a chunk, and a word in it when the link has one', () => {
    assert.deepEqual(placeFrom('146', '2'), { chunk: 146, word: 2 });
    assert.deepEqual(placeFrom(' 7 ', ' 0 '), { chunk: 7, word: 0 });
    // No word means the start of the sentence.
    assert.deepEqual(placeFrom('146', null), { chunk: 146, word: 0 });
    assert.deepEqual(placeFrom('0', ''), { chunk: 0, word: 0 });
  });

  it('says no to junk, so the book opens where she left off', () => {
    for (const chunk of [null, '', '  ', 'abc', '-1', '1.5', 'NaN', 'Infinity']) {
      assert.equal(
        placeFrom(chunk, '0'),
        null,
        `chunk ${JSON.stringify(chunk)} should name nothing`,
      );
    }
    // A word that is there and is junk spoils the link rather than quietly meaning the first word.
    for (const word of ['abc', '-1', '2.5', 'NaN']) {
      assert.equal(placeFrom('3', word), null, `word ${JSON.stringify(word)} should name nothing`);
    }
  });

  it('is only the coordinate a position and a bookmark already have, never a byte offset', () => {
    assert.equal(placeFrom(null, null), null);
  });
});

describe('what the address bar says about where she is', () => {
  const at = (query: string) => new URLSearchParams(query);

  it('names the chapter and the sentence, and a one-chapter document only the sentence', () => {
    assert.equal(addressFor(3, 146, at('')), '?chapter=3&chunk=146');
    assert.equal(addressFor(null, 146, at('')), '?chunk=146');
    assert.equal(addressFor(3, null, at('')), '?chapter=3');
    assert.equal(addressFor(null, null, at('')), null);
  });

  it('leaves a link alone while it is landing, and keeps its own word until she reads out of the sentence', () => {
    // Before any word is current the chunk is unknown, so the sentence the link named is not overwritten.
    assert.equal(addressFor(3, null, at('chapter=3&chunk=146&word=2')), null);
    assert.equal(addressFor(3, 146, at('chapter=3&chunk=146&word=2')), null);
    // Reading on to the next sentence tells the truth, and the old word goes with the old sentence.
    assert.equal(addressFor(3, 147, at('chapter=3&chunk=146&word=2')), '?chapter=3&chunk=147');
  });

  it('corrects an address that names somewhere she is not, such as a stale link that fell back', () => {
    assert.equal(addressFor(0, 12, at('chapter=0&chunk=zzz')), '?chapter=0&chunk=12');
    assert.equal(addressFor(2, 80, at('chapter=9&chunk=999')), '?chapter=2&chunk=80');
  });
});
