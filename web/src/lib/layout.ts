// Turns a document's text and a timeline into what the reading pane draws: paragraphs of sentences of
// words. Pure, so the awkward cases (a heading nobody narrated, a quote that opens a paragraph, a timeline
// that stops halfway) are tested without a browser.
//
// The text is the one coordinate space (AGENTS.md), so everything between the words is still on screen:
// punctuation and spaces stay with the sentence they trail, a line that was not narrated is its own plain
// paragraph, and the unnarrated tail of a long chapter follows the last word.
//
// Every run carries `o` and `e`, its byte range in the document. That is what lets a browser selection become
// a pair of byte offsets without a second coordinate space (D39).

import { indexToByte, CHUNK, END, START, type Word } from './timeline.ts';

/** A run of text, or a word that the highlight can land on (`word` indexes the timeline's words). */
export type Part =
  | { text: string; o: number; e: number; word?: undefined }
  | { text: string; o: number; e: number; word: number };

export interface Sentence {
  /** The sentence number from the timeline, or -1 for text that has no audio yet. */
  chunk: number;
  parts: Part[];
}

export interface Paragraph {
  sentences: Sentence[];
}

/**
 * `range` is a chapter's span in bytes. Only that part of the text is drawn: a chapter's timeline has words
 * for it and nothing else, and the rest of the book would otherwise be dumped before the first word and after
 * the last as unnarrated text.
 */
export function buildLayout(
  text: string,
  words: readonly Word[],
  map: Uint32Array,
  range?: readonly [start: number, end: number],
  base = 0,
): Paragraph[] {
  // `text` is the document text from byte `base` on, which is a chapter's slice when the reader holds only
  // that. Every offset in and out is still an offset into the whole text; `base` is subtracted to index the
  // slice and added back to report a run, so there is one coordinate space (D25).
  const table = indexToByte(text);
  const bytes = { at: (i: number) => table[i]! + base };
  const out: Paragraph[] = [];
  let para: Sentence[] = [];
  let sentence = null as Sentence | null;
  let lead = '';
  let leadByte = -1;
  const from = range ? map[range[0] - base]! : 0;
  const to = range ? map[range[1] - base]! : text.length;
  let cursor = from;

  const closeParagraph = () => {
    if (para.length > 0) out.push({ sentences: para });
    para = [];
    sentence = null;
  };
  const run = (from16: number, t: string): Part => ({
    text: t,
    o: bytes.at(from16),
    e: bytes.at(from16 + t.length),
  });
  const plain = (line: string, from16: number) => {
    const t = line.trim();
    if (!t) return;
    const start16 = from16 + (line.length - line.trimStart().length);
    out.push({ sentences: [{ chunk: -1, parts: [run(start16, t)] }] });
  };
  // The first line of a gap trails the sentence before it; with no sentence yet it is a line of its own.
  const trail = (line: string, from16: number) => {
    if (!line) return;
    if (sentence) sentence.parts.push(run(from16, line));
    else plain(line, from16);
  };
  const addLead = (t: string, from16: number) => {
    if (!lead) leadByte = from16;
    lead += t;
  };

  for (let i = 0; i < words.length; i++) {
    const w = words[i]!;
    const start = map[w[START]! - base]!;
    const end = map[w[END]! - base]!;
    const gap = text.slice(cursor, start);

    if (gap.includes('\n')) {
      const lines = gap.split('\n');
      // Each line's absolute UTF-16 start, so its bytes can be read without another conversion.
      let at = cursor;
      trail(lines[0]!, at);
      closeParagraph();
      for (let li = 1; li < lines.length - 1; li++) {
        at += lines[li - 1]!.length + 1;
        plain(lines[li]!, at);
      }
      at += lines[lines.length - 2]!.length + 1;
      addLead(lines[lines.length - 1]!, at);
      at += lines[lines.length - 1]!.length;
      cursor = at;
    } else if (gap) {
      // Trailing punctuation and spaces stay with the sentence they follow; at the very start they lead.
      if (sentence) sentence.parts.push(run(cursor, gap));
      else addLead(gap, cursor);
    }

    if (!sentence || sentence.chunk !== w[CHUNK]) {
      sentence = { chunk: w[CHUNK]!, parts: [] };
      para.push(sentence);
    }
    if (lead) {
      sentence.parts.push(run(leadByte, lead));
      lead = '';
      leadByte = -1;
    }
    sentence.parts.push({ text: text.slice(start, end), word: i, o: w[START]!, e: w[END]! });
    cursor = end;
  }

  // The tail: whatever follows the last word, narrated or not.
  const lines = text.slice(cursor, to).split('\n');
  // Only punctuation and spaces trail the last narrated sentence. Words after them have no audio, so they
  // are a sentence of their own and do not take on the read tint of the one before.
  const first = lines[0]!;
  const punct = first.match(/^[^\p{L}\p{N}]*/u)![0];
  trail(punct, cursor);
  const rest = first.slice(punct.length);
  if (rest.trim()) {
    const unnarrated: Sentence = { chunk: -1, parts: [run(cursor + punct.length, rest.trimEnd())] };
    if (sentence) para.push(unnarrated);
    else out.push({ sentences: [unnarrated] });
  }
  closeParagraph();
  let at = cursor + first.length + 1;
  for (const line of lines.slice(1)) {
    plain(line, at);
    at += line.length + 1;
  }
  return out;
}
