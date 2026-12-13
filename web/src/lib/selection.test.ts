import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Annotation } from './api.ts';
import type { Part } from './layout.ts';
import { byteInRun, rangeOf, runsFor } from './selection.ts';

describe('byteInRun', () => {
  it('measures a run in UTF-8 bytes, not UTF-16 units', () => {
    // "Café" is five bytes and four UTF-16 units.
    assert.equal(byteInRun(0, 'Café', 0), 0);
    assert.equal(byteInRun(0, 'Café', 3), 3);
    assert.equal(byteInRun(0, 'Café', 4), 5);
    assert.equal(byteInRun(10, 'Café', 4), 15);
    // A curly quote and an em dash are three bytes each.
    assert.equal(byteInRun(0, '“no” — yes', 1), 3);
  });
});

describe('rangeOf', () => {
  it('orders two endpoints into a range, whichever way the drag went', () => {
    const a = { o: 0, text: 'One. ', offset: 0 };
    const b = { o: 5, text: 'Two.', offset: 3 };
    assert.deepEqual(rangeOf(a, b), { start: 0, end: 8 });
    assert.deepEqual(rangeOf(b, a), { start: 0, end: 8 });
  });

  it('spans two paragraphs, because each endpoint carries its own run', () => {
    const first = { o: 0, text: 'One. ', offset: 4 };
    const second = { o: 20, text: 'Two.', offset: 2 };
    assert.deepEqual(rangeOf(first, second), { start: 4, end: 22 });
  });
});

describe('runsFor', () => {
  const mark = (over: Partial<Annotation>): Annotation => ({
    id: 'm',
    start: 0,
    end: 3,
    quote: '',
    note: '',
    color: 'sky',
    stale: false,
    created_at: '',
    updated_at: '',
    ...over,
  });

  it('leaves an unmarked part whole', () => {
    const part: Part = { text: 'abc', o: 0, e: 3 };
    const runs = runsFor(part, []);
    assert.equal(runs.length, 1);
    assert.equal(runs[0]!.mark, undefined);
  });

  it('styles a word whole, because a word is never split', () => {
    const part: Part = { text: 'word', o: 10, e: 14, word: 2 };
    const runs = runsFor(part, [mark({ start: 11, end: 13 })]);
    assert.equal(runs.length, 1);
    assert.equal(runs[0]!.word, 2);
    assert.equal(runs[0]!.mark?.id, 'm');
  });

  it('splits un-narrated text at the mark, so a highlight inside it is exact', () => {
    const part: Part = { text: ' ab ', o: 0, e: 4 };
    const runs = runsFor(part, [mark({ start: 1, end: 3 })]);
    assert.deepEqual(
      runs.map((r) => [r.text, r.mark?.id ?? '']),
      [
        [' ', ''],
        ['ab', 'm'],
        [' ', ''],
      ],
    );
  });

  it('marks the run that ends at a note-bearing mark, once', () => {
    const part: Part = { text: 'ab', o: 0, e: 2 };
    const runs = runsFor(part, [mark({ start: 0, end: 2, note: 'a thought' })]);
    assert.equal(runs.length, 1);
    assert.equal(runs[0]!.noteAtEnd, true);
  });

  it('lets the later mark win where two overlap', () => {
    const part: Part = { text: 'abcd', o: 0, e: 4, word: 0 };
    const runs = runsFor(part, [
      mark({ id: 'old', start: 0, end: 4 }),
      mark({ id: 'new', start: 1, end: 3 }),
    ]);
    assert.equal(runs[0]!.mark?.id, 'new');
  });
});

describe('rangeOf with a snap', () => {
  it('uses the caller to snap a word endpoint to the word boundary', () => {
    const a = { o: 5, text: 'Call', offset: 2, word: true };
    const b = { o: 5, text: 'Call', offset: 4, word: true };
    const snapped = rangeOf(a, b, (p, side) => (p.word ? (side === 'start' ? 5 : 9) : 0));
    assert.deepEqual(snapped, { start: 5, end: 9 });
  });
});
