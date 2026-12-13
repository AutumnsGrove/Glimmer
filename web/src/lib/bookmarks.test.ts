import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Annotation, Bookmark, Chapter } from './api.ts';
import {
  chapterHeading,
  formatClock,
  markGroups,
  onSentence,
  placeOf,
  writeSettled,
} from './bookmarks.ts';
import type { Word } from './timeline.ts';

const b = (over: Partial<Bookmark>): Bookmark => ({
  id: 'b',
  chunk: 0,
  chapter: 0,
  word: 0,
  note: '',
  text: 'Call me Ishmael.',
  created_at: '2026-12-13T09:00:00.000Z',
  ...over,
});

const chapter = (idx: number, title: string): Chapter => ({
  idx,
  title,
  level: 1,
  start: 0,
  end: 10,
});

// A timeline word: [byteStart, byteEnd, startMs, endMs, chunk, index].
const w = (chunk: number, index: number, startMs: number): Word =>
  [0, 1, startMs, startMs + 100, chunk, index] as const;

describe('formatClock', () => {
  it('reads as minutes and seconds, and adds hours rather than printing 90:00', () => {
    assert.equal(formatClock(0), '0:00');
    assert.equal(formatClock(9_400), '0:09');
    assert.equal(formatClock(21_000), '0:21');
    assert.equal(formatClock(75_000), '1:15');
    assert.equal(formatClock(5_400_000), '1:30:00');
  });

  it('says nothing for a time it does not have', () => {
    assert.equal(formatClock(-1), '');
    assert.equal(formatClock(Number.NaN), '');
  });
});

describe('onSentence', () => {
  it('finds the bookmark on a sentence and ignores the others', () => {
    const list = [b({ id: 'a', chunk: 2 }), b({ id: 'c', chunk: 4 })];
    assert.equal(onSentence(list, 2)?.id, 'a');
    assert.equal(onSentence(list, 4)?.id, 'c');
    assert.equal(onSentence(list, 3), undefined);
  });
});

describe('placeOf', () => {
  it('names the sentence and the word inside it, the pair progress stores', () => {
    assert.deepEqual(placeOf(w(7, 3, 1000)), { chunk: 7, word: 3 });
    assert.equal(placeOf(undefined), null);
  });
});

describe('chapterHeading', () => {
  it('names the chapter and its title, and does not say the number twice', () => {
    assert.equal(chapterHeading(chapter(0, 'Loomings')), 'Chapter 1 · Loomings');
    assert.equal(chapterHeading(chapter(2, '  ')), 'Chapter 3');
  });
});

describe('markGroups', () => {
  const chapters = [chapter(0, 'Loomings'), chapter(1, 'The Spouter-Inn')];
  const list = [
    b({
      id: 'later',
      chapter: 1,
      chunk: 5,
      word: 0,
      text: 'Queequeg was a native.',
      created_at: 't3',
    }),
    b({
      id: 'first',
      chapter: 0,
      chunk: 2,
      word: 1,
      text: 'This is my substitute.',
      created_at: 't2',
    }),
    b({ id: 'start', chapter: 0, chunk: 0, word: 0, text: 'Call me Ishmael.', created_at: 't1' }),
  ];

  it('groups by chapter and sorts by sentence then word, whatever order it was given', () => {
    const groups = markGroups(list, [], chapters, new Map());
    assert.deepEqual(
      groups.map((g) => ({ chapter: g.chapter, title: g.title })),
      [
        { chapter: 0, title: 'Chapter 1 · Loomings' },
        { chapter: 1, title: 'Chapter 2 · The Spouter-Inn' },
      ],
    );
    assert.deepEqual(
      groups[0]!.marks.map((m) => m.id),
      ['start', 'first'],
    );
    assert.deepEqual(
      groups[1]!.marks.map((m) => m.id),
      ['later'],
    );
  });

  it('labels a bookmark and fills its clock only from a chapter whose timings it has', () => {
    const timings = new Map<number, readonly Word[]>([
      [0, [w(0, 0, 0), w(2, 0, 21_000), w(2, 1, 22_000)]],
    ]);
    const groups = markGroups(list, [], chapters, timings);
    const [start, first] = groups[0]!.marks;
    assert.equal(start!.label, 'Bookmark');
    assert.equal(start!.clock, '0:00');
    // The marked word's own time, not the sentence's first word.
    assert.equal(first!.clock, '0:22');
    // Chapter 1 has no timings loaded, so its mark keeps its sentence and loses only the clock.
    assert.equal(groups[1]!.marks[0]!.clock, '');
    assert.equal(groups[1]!.marks[0]!.excerpt, 'Queequeg was a native.');
  });

  it('leaves out a chapter the document does not have', () => {
    const groups = markGroups([b({ chapter: 9 })], [], chapters, new Map());
    assert.deepEqual(groups, []);
  });
});

describe('writeSettled', () => {
  const list = [b({ id: 'a', chunk: 3 }), b({ id: 'z', chunk: 7 })];

  it('reads a failed add as landed when the fresh list has that sentence', () => {
    assert.equal(writeSettled({ kind: 'add', chunk: 3 }, list), true);
    assert.equal(writeSettled({ kind: 'add', chunk: 4 }, list), false);
  });

  it('reads a failed remove as landed when the fresh list no longer has that id', () => {
    assert.equal(writeSettled({ kind: 'remove', id: 'gone' }, list), true);
    assert.equal(writeSettled({ kind: 'remove', id: 'a' }, list), false);
  });
});

describe('markGroups with highlights', () => {
  const a = (over: Partial<Annotation>): Annotation => ({
    id: 'a',
    start: 0,
    end: 5,
    quote: 'Call me',
    note: '',
    color: 'sky',
    stale: false,
    created_at: '2026-12-13T09:00:00.000Z',
    updated_at: '2026-12-13T09:00:00.000Z',
    ...over,
  });
  // A word with a real byte start, so a highlight and a bookmark can be ordered against each other.
  const wb = (chunk: number, index: number, start: number, ms: number): Word =>
    [start, start + 1, ms, ms + 100, chunk, index] as const;

  it('labels a highlight by its color, adds note when it has one, and interleaves by position', () => {
    const chapters = [chapter(0, 'Loomings')];
    const timings = new Map<number, readonly Word[]>([[0, [wb(0, 0, 0, 0), wb(3, 0, 20, 5000)]]]);
    const groups = markGroups(
      [b({ id: 'bm', chunk: 3, word: 0, chapter: 0 })],
      [a({ id: 'an', start: 0, end: 5, color: 'rose', note: 'a thought' })],
      chapters,
      timings,
    );
    assert.deepEqual(
      groups[0]!.marks.map((m) => m.id),
      ['an', 'bm'],
    );
    const highlight = groups[0]!.marks[0]!;
    assert.equal(highlight.label, 'Rose · note');
    assert.equal(highlight.kind, 'note');
    assert.equal(highlight.clock, '0:00');
    assert.equal(groups[0]!.marks[1]!.label, 'Bookmark');
    assert.equal(groups[0]!.marks[1]!.clock, '0:05');
  });

  it('is a highlight, not a note, when there is no note', () => {
    const groups = markGroups([], [a({ color: 'green' })], [chapter(0, 'One')], new Map());
    assert.equal(groups[0]!.marks[0]!.kind, 'highlight');
    assert.equal(groups[0]!.marks[0]!.label, 'Green');
  });
});
