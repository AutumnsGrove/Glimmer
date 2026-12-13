import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Paragraph } from './layout.ts';
import { around, paragraphChars, placeholderHeight, wordParagraphs } from './window.ts';

const para = (...words: (number | undefined)[]): Paragraph => ({
  sentences: [
    {
      chunk: 0,
      parts: words.map((w) =>
        w === undefined ? { text: ', ', o: 0, e: 2 } : { text: 'ab', o: 0, e: 2, word: w },
      ),
    },
  ],
});

describe('window', () => {
  it('finds the paragraph each word is drawn in', () => {
    const got = wordParagraphs([para(0, undefined, 1), para(), para(2, 3)], 5);
    assert.deepEqual([...got], [0, 0, 2, 2, -1]);
  });

  it('counts the characters of a paragraph', () => {
    assert.equal(paragraphChars(para(0, undefined, 1)), 6);
  });

  it('takes the paragraphs around a place and stays inside the chapter', () => {
    assert.deepEqual(around(5, 20, 2), [3, 4, 5, 6, 7]);
    assert.deepEqual(around(0, 20, 2), [0, 1, 2]);
    assert.deepEqual(around(19, 20, 2), [17, 18, 19]);
    assert.deepEqual(around(-1, 20, 2), []);
    assert.deepEqual(around(0, 0, 2), []);
  });

  it('keeps what was measured, else estimates from length', () => {
    assert.equal(placeholderHeight(120, 500, 0.4, 28), 120);
    assert.equal(placeholderHeight(undefined, 500, 0.4, 28), 200);
    assert.equal(placeholderHeight(undefined, 10, 0.4, 28), 28);
    assert.equal(placeholderHeight(undefined, 140, 0, 28), 56);
  });
});
