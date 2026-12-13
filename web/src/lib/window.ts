// Which paragraphs of a chapter are drawn. A long chapter is thousands of sentences and tens of thousands of
// words, each its own span; drawing all of them makes the page too heavy for a phone (#49). The reader draws
// the paragraphs near the screen and the playhead and holds an empty box of the right height for the rest.
// Pure, so the arithmetic is tested without a browser.

import type { Paragraph } from './layout.ts';

/** For each timeline word, the paragraph it is drawn in, so the one holding the playhead is always drawn. */
export function wordParagraphs(paragraphs: readonly Paragraph[], words: number): Int32Array {
  const out = new Int32Array(words).fill(-1);
  paragraphs.forEach((para, p) => {
    for (const s of para.sentences) {
      for (const part of s.parts) {
        if (part.word !== undefined && part.word < words) out[part.word] = p;
      }
    }
  });
  return out;
}

/** How many characters a paragraph holds, which is what its height is estimated from before it is drawn. */
export function paragraphChars(para: Paragraph): number {
  let n = 0;
  for (const s of para.sentences) for (const part of s.parts) n += part.text.length;
  return n;
}

/** The paragraph numbers from `index - radius` to `index + radius`, kept inside `0..count - 1`. */
export function around(index: number, count: number, radius: number): number[] {
  if (index < 0 || count <= 0) return [];
  const out: number[] = [];
  for (let p = Math.max(0, index - radius); p <= Math.min(count - 1, index + radius); p++)
    out.push(p);
  return out;
}

/**
 * The height of a paragraph that is not drawn: what it was when last drawn at this width, else a guess from
 * its length and how tall the paragraphs drawn so far are per character. `perChar` is 0 until one is drawn,
 * and then a plain average of a line is the best that is known.
 */
export function placeholderHeight(
  measured: number | undefined,
  chars: number,
  perChar: number,
  line: number,
): number {
  if (measured !== undefined) return measured;
  if (perChar > 0) return Math.max(line, Math.ceil(chars * perChar));
  return Math.max(line, Math.ceil(chars / 70) * line);
}
