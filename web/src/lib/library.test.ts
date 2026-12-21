import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { DocumentSummary, Job } from './api.ts';
import {
  continueWith,
  countWords,
  deleteMessage,
  coverHue,
  everyPage,
  coverLetter,
  formatDuration,
  isFinished,
  isReading,
  isArticle,
  isPlainCover,
  byline,
  metaLine,
  articleMeta,
  shelfStatus,
  narrationStatus,
  readFraction,
  recordingByDoc,
  anyRecording,
  visible,
  originChips,
  originFilter,
  originLabel,
  originHue,
  inOrigin,
  sectionHeading,
  tintHue,
} from './library.ts';

function doc(over: Partial<DocumentSummary> = {}): DocumentSummary {
  return {
    id: 'a',
    title: 'Notes',
    author: '',
    origin: '',
    source: 'paste',
    word_count: 1200,
    chapters: 1,
    chunks: 10,
    narrated: 0,
    duration_ms: null,
    spent_micro_usd: 0,
    progress: null,
    created_at: '2026-12-01T00:00:00.000Z',
    ...over,
  };
}
const at = (chunk: number, updated_at = '2026-12-02T00:00:00.000Z') => ({
  chunk,
  chapter: 0,
  word: 0,
  updated_at,
});

describe('reading state', () => {
  it('is reading from the first save until the last chunk', () => {
    assert.equal(isReading(doc()), false);
    assert.equal(isReading(doc({ progress: at(0) })), true);
    assert.equal(isReading(doc({ progress: at(8) })), true);
    assert.equal(isFinished(doc({ progress: at(9) })), true);
    assert.equal(isReading(doc({ progress: at(9) })), false);
  });

  it('measures how far along, and never finishes a document with no chunks', () => {
    assert.equal(readFraction(doc({ progress: at(5) })), 0.5);
    assert.equal(readFraction(doc({ progress: at(9) })), 1);
    assert.equal(readFraction(doc()), 0);
    assert.equal(isFinished(doc({ chunks: 0, progress: at(0) })), false);
  });
});

describe('visible', () => {
  const docs = [
    doc({ id: '1', title: 'Moby-Dick', source: 'epub', progress: at(2) }),
    doc({ id: '2', title: 'Meditations', narrated: 10, duration_ms: 540_000 }),
    doc({ id: '3', title: 'Notes on a quiet week', narrated: 4 }),
    doc({ id: '4', title: 'Harbor piece', origin: 'harbor', source: 'url' }),
  ];
  const ids = (list: DocumentSummary[]) => list.map((d) => d.id).join();

  it('applies each status filter and keeps the order it was given', () => {
    assert.equal(ids(visible(docs, 'all', '')), '1,2,3,4');
    assert.equal(ids(visible(docs, 'reading', '')), '1');
    assert.equal(ids(visible(docs, 'finished', '')), '');
    assert.equal(ids(visible(docs, 'narrated', '')), '2');
    assert.equal(ids(visible(docs, 'not-narrated', '')), '1,3,4');
    assert.equal(ids(visible([...docs, doc({ id: '5', progress: at(9) })], 'finished', '')), '5');
  });

  it('filters by origin view, and searches only inside it', () => {
    assert.equal(ids(visible(docs, 'all', '', 'mine')), '1,2,3');
    assert.equal(ids(visible(docs, 'all', '', originFilter('harbor'))), '4');
    assert.equal(ids(visible(docs, 'all', 'harbor', 'mine')), '');
    assert.equal(ids(visible(docs, 'all', 'harbor', 'all')), '4');
  });

  it('searches titles without caring about case or edge spaces', () => {
    assert.equal(ids(visible(docs, 'all', '  MED ')), '2');
    assert.equal(ids(visible(docs, 'not-narrated', 'quiet')), '3');
    assert.equal(ids(visible(docs, 'reading', 'quiet')), '');
  });
});

describe('the origin chips', () => {
  it('shows Mine and All always, and an app only when documents carry it', () => {
    assert.deepEqual(
      originChips([]).map((c) => c.label),
      ['Mine', 'All'],
    );
    assert.deepEqual(
      originChips([doc()]).map((c) => c.label),
      ['Mine', 'All'],
    );
    assert.deepEqual(
      originChips([
        doc({ origin: 'zeta' }),
        doc({ origin: 'harbor' }),
        doc({ origin: 'polaris' }),
        doc({ origin: 'alpha' }),
      ]).map((c) => c.label),
      ['Mine', 'Harbor', 'Polaris', 'Alpha', 'Zeta', 'All'],
    );
  });

  it('names and tints known apps, and gives any other a readable neutral one', () => {
    assert.equal(originLabel(''), 'Mine');
    assert.equal(originLabel('harbor'), 'Harbor');
    assert.equal(originLabel('my-notebook'), 'My Notebook');
    assert.equal(originHue('harbor'), 225);
    assert.equal(originHue('ink'), 335);
    assert.equal(originHue('polaris'), 165);
    assert.equal(originHue('my-notebook'), 295);
    assert.equal(inOrigin(doc({ origin: '' }), 'mine'), true);
    assert.equal(inOrigin(doc({ origin: 'harbor' }), 'mine'), false);
    assert.equal(inOrigin(doc({ origin: 'Harbor' }), originFilter('HARBOR')), true);
    assert.equal(inOrigin(doc({ origin: 'harbor' }), 'all'), true);
  });

  it('treats prototype keys as ordinary unknown apps, never as known ones', () => {
    const chips = originChips([
      doc({ id: '1', origin: 'constructor' }),
      doc({ id: '2', origin: 'toString' }),
      doc({ id: '3', origin: 'harbor' }),
    ]);
    assert.deepEqual(
      chips.map((c) => c.label),
      ['Mine', 'Harbor', 'Constructor', 'Tostring', 'All'],
    );
    assert.equal(originLabel('constructor'), 'Constructor');
    assert.equal(originLabel('toString'), 'Tostring');
    assert.equal(originHue('constructor'), 295);
    assert.equal(originHue('toString'), 295);
  });

  it('names the section for the view', () => {
    assert.equal(sectionHeading('mine'), 'Books');
    assert.equal(sectionHeading('all'), 'Recent');
    assert.equal(sectionHeading(originFilter('ink')), 'Articles');
  });
});

describe('books and articles', () => {
  it('treats an app document as an article, and a text added here as a plain cover', () => {
    assert.equal(isArticle(doc({ origin: 'harbor' })), true);
    assert.equal(isArticle(doc()), false);
    assert.equal(isPlainCover(doc({ source: 'paste' })), true);
    assert.equal(isPlainCover(doc({ source: 'paste', author: 'Someone' })), false);
    assert.equal(isPlainCover(doc({ source: 'epub' })), false);
    assert.equal(isPlainCover(doc({ source: 'url' })), false);
    assert.equal(isPlainCover(doc({ source: 'paste', origin: 'harbor' })), false);
  });
});

describe('tintHue', () => {
  it('leaves a book hue outside 40 degrees of the pill alone', () => {
    assert.equal(tintHue(215, 80), 215);
    assert.equal(tintHue(70, 30), 70);
    assert.equal(tintHue(40, 80), 40);
    assert.equal(tintHue(350, 80), 350);
  });

  it('steps a hue inside 40 degrees to 40 degrees past the pill, on its own side', () => {
    assert.equal(tintHue(35, 30), 70);
    assert.equal(tintHue(25, 30), 350);
    assert.equal(tintHue(5, 355), 35);
    assert.equal(tintHue(30, 30), 70);
    assert.equal(tintHue(5, 30), 350);
  });

  it('never steps a tint for the neutral Chalk pill', () => {
    assert.equal(tintHue(35, null), 35);
    assert.equal(tintHue(80, null), 80);
  });
});

describe('continueWith', () => {
  it('picks the unfinished document read most recently', () => {
    const docs = [
      doc({ id: 'old', progress: at(2, '2026-12-01T09:00:00.000Z') }),
      doc({ id: 'new', progress: at(3, '2026-12-03T09:00:00.000Z') }),
      doc({ id: 'done', progress: at(9, '2026-12-09T09:00:00.000Z') }),
      doc({ id: 'unread' }),
    ];
    assert.equal(continueWith(docs)?.id, 'new');
  });

  it('is null when nothing is in progress', () => {
    assert.equal(continueWith([doc(), doc({ progress: at(9) })]), null);
    assert.equal(continueWith([]), null);
  });
});

describe('words on the shelf', () => {
  it('formats durations', () => {
    assert.equal(formatDuration(5_000), '1 min');
    assert.equal(formatDuration(9 * 60_000), '9 min');
    assert.equal(formatDuration(3 * 3_600_000 + 5 * 60_000), '3 h 05 m');
  });

  it('says what an article carries and what a row says about itself', () => {
    assert.equal(articleMeta(doc()), '1,200 words · Not narrated');
    assert.equal(articleMeta(doc({ progress: at(5) })), '1,200 words · Listened 50%');
    assert.equal(articleMeta(doc({ narrated: 10, duration_ms: 540_000 })), '9 min · Narrated');
    assert.equal(shelfStatus(doc()), 'Not narrated');
    assert.equal(shelfStatus(doc({ progress: at(5) })), '50% read');
    assert.equal(shelfStatus(doc({ progress: at(9) })), 'Finished');
    assert.equal(shelfStatus(doc(), job()), 'Narrating, 62%');
  });

  it('says what a document is and how far narration got', () => {
    assert.equal(metaLine(doc()), 'Text · 1,200 words · Not narrated');
    assert.equal(metaLine(doc({ source: 'epub' })), 'Book · 1,200 words · Not narrated');
    assert.equal(metaLine(doc({ source: 'url' })), 'Saved link · 1,200 words · Not narrated');
    assert.equal(
      metaLine(doc({ narrated: 6, duration_ms: 120_000 })),
      'Text · 1,200 words · Part narrated, 60%',
    );
    assert.equal(metaLine(doc({ narrated: 10, duration_ms: 540_000 })), 'Text · 9 min · Narrated');
    assert.equal(
      metaLine(doc({ narrated: 10, duration_ms: 540_000, spent_micro_usd: 80_000 })),
      'Text · 9 min · Narrated · $0.08 paid',
    );
    // A book narrated by the boxes says nothing about money.
    assert.equal(metaLine(doc({ spent_micro_usd: 0 })), 'Text · 1,200 words · Not narrated');
    assert.equal(
      metaLine(doc({ narrated: 10, duration_ms: 540_000, progress: at(9) })),
      'Text · 9 min · Finished',
    );
    assert.match(metaLine(doc({ chunks: 1000, narrated: 999 })), /99%/);
  });

  it('gives each cover a letter and a stable hue', () => {
    assert.equal(coverLetter('  “the time machine”'), 'T');
    assert.equal(coverLetter('Éclair'), 'É');
    assert.equal(coverLetter('***'), '·');
    assert.equal(coverHue('abc'), coverHue('abc'));
    assert.ok(coverHue('abc') >= 0 && coverHue('abc') < 360);
  });
});

describe('everyPage', () => {
  it('follows the cursor to the end, so the shelf is the whole library', async () => {
    const pages = [
      { items: ['a', 'b'], next: 'c1' },
      { items: ['c', 'd'], next: 'c2' },
      { items: ['e'], next: null },
    ];
    const asked: (string | null)[] = [];
    const got = await everyPage(async (cursor) => {
      asked.push(cursor);
      return pages[asked.length - 1]!;
    });
    assert.deepEqual(got, ['a', 'b', 'c', 'd', 'e']);
    assert.deepEqual(asked, [null, 'c1', 'c2']);
  });

  it('stops when the server hands back a cursor it already gave', async () => {
    let calls = 0;
    const got = await everyPage(async () => {
      calls++;
      return { items: [calls], next: 'same' };
    });
    assert.deepEqual(got, [1, 2]);
    assert.equal(calls, 2);
  });
});

describe('the delete dialog wording', () => {
  it('spells out thousands, singular and plural', () => {
    assert.equal(countWords(0, 'sentence', 'sentences'), 'no sentences');
    assert.equal(countWords(1, 'sentence', 'sentences'), '1 sentence');
    assert.equal(countWords(1204, 'sentence', 'sentences'), '1,204 sentences');
    assert.equal(countWords(1, 'word', 'words'), '1 word');
  });

  it('says what goes and what stays', () => {
    assert.equal(
      deleteMessage({ chunks: 1204, words: 211000, text_bytes: 1234567 }),
      'This removes the text and your place: 1,204 sentences and 211,000 words. Recordings stay in the vault.',
    );
    assert.equal(
      deleteMessage({ chunks: 0, words: 0, text_bytes: 0 }),
      'This removes the text and your place: no sentences and no words. Recordings stay in the vault.',
    );
  });
});

function job(over: Partial<Job> = {}): Job {
  return {
    id: 'j1',
    document: 'a',
    state: 'running',
    model: 'kokoro-82m',
    voice: 'af_heart',
    route: 'auto',
    fresh: false,
    chapter: null,
    attempts: 1,
    done: 62,
    total: 100,
    last_error: '',
    created_at: '2026-12-02T00:00:00.000Z',
    finished_at: null,
    retry_at: null,
    ...over,
  };
}

describe('what is recording', () => {
  it('says a book is being narrated while a job runs, not what was stored', () => {
    // Stored narration says 60%; the job says 62%. The present tense wins.
    const d = doc({ narrated: 6, duration_ms: 120_000 });
    assert.equal(narrationStatus(d, job()), 'Narrating, 62%');
    assert.equal(metaLine(d, job()), 'Text · 1,200 words · Narrating, 62%');
    assert.equal(narrationStatus(d), 'Part narrated, 60%');
  });

  it('is never 100 while it runs, and leaves the number off when it has none', () => {
    assert.equal(narrationStatus(doc(), job({ done: 100, total: 100 })), 'Narrating, 99%');
    assert.equal(narrationStatus(doc(), job({ done: 0, total: 0 })), 'Narrating');
  });

  it('says a queued job is waiting, with no percentage to invent', () => {
    assert.equal(narrationStatus(doc(), job({ state: 'queued', done: 0 })), 'Waiting to narrate');
  });

  it('does not let a job on one document touch another', () => {
    const jobs = recordingByDoc([job({ document: 'a' })]);
    const a = doc({ id: 'a' });
    const b = doc({ id: 'b', narrated: 5 });
    assert.equal(narrationStatus(a, jobs.get(a.id) ?? null), 'Narrating, 62%');
    assert.equal(narrationStatus(b, jobs.get(b.id) ?? null), 'Part narrated, 50%');
  });

  it('prefers the running job to a queued one, and ignores jobs that ended', () => {
    const jobs = recordingByDoc([
      job({ id: 'q', state: 'queued' }),
      job({ id: 'r', state: 'running' }),
      job({ id: 'x', document: 'c', state: 'done' }),
    ]);
    assert.equal(jobs.get('a')?.id, 'r');
    assert.equal(jobs.has('c'), false);
  });

  it('asks again only while something is recording', () => {
    assert.equal(anyRecording(recordingByDoc([])), false);
    assert.equal(anyRecording(recordingByDoc([job()])), true);
  });
});

describe('author', () => {
  it('is the line under a title, and is nothing when the source names nobody', () => {
    assert.equal(byline(doc({ author: 'Dan Simmons' })), 'Dan Simmons');
    assert.equal(byline(doc({ author: '  ' })), '');
    assert.equal(byline(doc()), '');
  });

  it('is found by the search box beside the title', () => {
    const docs = [
      doc({ id: '1', title: 'Hyperion', author: 'Dan Simmons' }),
      doc({ id: '2', title: 'Notes' }),
    ];
    assert.deepEqual(
      visible(docs, 'all', 'simmons').map((d) => d.id),
      ['1'],
    );
    assert.deepEqual(
      visible(docs, 'all', 'notes').map((d) => d.id),
      ['2'],
    );
  });
});
