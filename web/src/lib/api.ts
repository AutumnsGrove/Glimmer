// The client for /api/v1 (docs/API.md). Types follow the contract; nothing here is clever. Errors come back as
// {"error": "..."} that already say what happened and what to do, so they are passed to the UI as they are.

import type { Look } from './appearance.ts';
import type { Word } from './timeline.ts';

export interface Progress {
  chunk: number;
  /** The chapter that sentence is in, so a document opens in the right one. */
  chapter: number;
  word: number;
  updated_at: string;
}

/** A place in a document worth coming back to: a sentence and a word within it (D37). */
export type MarkColor = 'sky' | 'rose' | 'green' | 'violet';

/** A highlight: a byte range of the document and an optional note (D38). */
export interface Annotation {
  id: string;
  start: number;
  end: number;
  quote: string;
  note: string;
  color: MarkColor;
  /** True when a reparse has moved the text under this range (#42). Never dropped, never hidden. */
  stale: boolean;
  created_at: string;
  updated_at: string;
}

/** What a delete would remove, measured by the service without changing anything (D32). */
export interface WouldRemove {
  chunks: number;
  words: number;
  text_bytes: number;
}

export interface DeleteResult {
  removed: boolean;
  would_remove?: WouldRemove;
  error?: string;
}

export interface SystemInfo {
  version: string;
  updates_configured: boolean;
  /** Whether a chapter-granularity entry is in the chain, so a narration can ask for it explicitly. */
  paid_voice: boolean;
}

/** The watcher's answer to a check (docs/API.md §7). */
export interface UpdateAvailable {
  current: string;
  latest: string;
  latest_digest: string;
  checked_at: string;
  update_available: boolean;
}

export interface UpdateResult {
  status: 'ok' | 'failed' | 'skipped';
  detail: string;
  target: string;
  finished_at: string;
}

export interface UpdateState {
  configured: boolean;
  watcher: 'alive' | 'silent';
  heartbeat: string;
  available: UpdateAvailable | null;
  result: UpdateResult | null;
  pending: boolean;
}

export interface Bookmark {
  id: string;
  chunk: number;
  /** The chapter the sentence is in, so the list can group without knowing where chapters begin. */
  chapter: number;
  word: number;
  note: string;
  /** The sentence itself, so the list can show what the bookmark is on without loading a timeline. */
  text: string;
  created_at: string;
}

export interface Chapter {
  idx: number;
  title: string;
  level: number;
  start: number;
  end: number;
}

/** One row of GET /documents: no text, but enough to say how far along a document is (docs/API.md). */
export interface DocumentSummary {
  id: string;
  title: string;
  /** Who the source says wrote it (an epub's creator); empty when it names nobody. */
  author: string;
  /** The app that sent it through the API (harbor, ink, polaris); empty for one added in Glimmer (D62). */
  origin: string;
  source: string;
  word_count: number;
  chapters: number;
  chunks: number;
  /** Chunks that need nothing more in the default voice: recorded, or with nothing to say. */
  narrated: number;
  /** Recorded length so far, null before anything is recorded. */
  duration_ms: number | null;
  /** What the paid fallback was billed for this book, in millionths of a dollar (D36). Zero is the usual. */
  spent_micro_usd: number;
  progress: Progress | null;
  created_at: string;
}

export interface Doc {
  id: string;
  title: string;
  /** The app that sent it through the API (harbor, ink, polaris); empty for one added in Glimmer (D62). */
  origin: string;
  source: string;
  word_count: number;
  chunks: number;
  /** The voice it is read in: that of its latest narration, else the default (D30). */
  model: string;
  voice: string;
  created_at: string;
  chapters: Chapter[];
  progress: Progress | null;
  /** What the paid fallback was billed for this book, in millionths of a dollar (D36). */
  spent_micro_usd: number;
  /** Left out of GET /documents/{id}?text=none, which is how the reader asks: it takes a chapter's text from
   *  the timeline instead (#49). */
  text?: string;
}

export interface Job {
  id: string;
  document: string;
  state: 'queued' | 'running' | 'done' | 'failed' | 'cancelled';
  model: string;
  voice: string;
  /** How the job was asked to narrate: auto falls through the chain, paid asks the chapter entry. */
  route: 'auto' | 'paid';
  /** True when the job is recording a fresh take of one chapter (D56). */
  fresh: boolean;
  chapter: number | null;
  attempts: number;
  done: number;
  total: number;
  last_error: string;
  created_at: string;
  finished_at: string | null;
  retry_at: string | null;
}

export interface Timeline {
  chapter: Chapter;
  model: string;
  voice: string;
  chunks: number;
  narrated: number;
  ready: boolean;
  /** The document-wide index of the chapter's first speakable sentence, or -1 for a chapter with nothing to
   *  read. It is what places a position in a chapter nothing has recorded yet (#48). */
  first_chunk: number;
  duration_ms: number;
  audio: string | null;
  audio_bytes: number;
  /** Present when the chapter was recorded whole in more than one file, in play order. The word times are
   *  already continuous across them, so one clock drives the highlight. */
  parts: { audio: string; bytes: number; duration_ms: number }[];
  words: Word[];
  /** The chapter's slice of the document text, present when the timeline was asked for it. */
  text?: string;
  /** The byte offset in the whole text where `text` begins. Word offsets stay offsets into the whole text. */
  text_start?: number;
}

/** A document's look: what it shows, and whether that is its own or the library's. */
export interface DocLook {
  appearance: Look;
  own: boolean;
}

/** One model of GET /voices, with its chain in order. Entry names are machines and are never shown. */
export interface Catalogue {
  id: string;
  timings: 'word' | 'char' | 'none';
  cost_per_audio_hour_usd: number;
  default_voice: string;
  voices: string[];
  voices_error?: string;
  entries: {
    name: string;
    /** The answer to a live probe made for this request, not the breaker's memory. */
    online: boolean;
    failures: number;
    open_until: string | null;
    last_error: string;
    timings?: 'word' | 'char' | 'none';
    cost_per_audio_hour_usd?: number;
    granularity?: 'sentence' | 'chapter';
  }[];
}

/** How far each chapter is recorded in the document's voice (GET /documents/{id}/narration). */
export interface ChapterNarration {
  idx: number;
  chunks: number;
  narrated: number;
  duration_ms: number;
  /** What this chapter cost the provider, in millionths of a dollar (D36). Zero when a box narrated it. */
  spent_micro_usd: number;
}

async function text(path: string): Promise<string> {
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`);
  } catch {
    throw new ApiError(0, 'Glimmer cannot be reached. Check your connection and try again.');
  }
  if (!res.ok) {
    const data = await res.json().catch(() => null);
    throw new ApiError(res.status, data?.error ?? `The service answered ${res.status}.`);
  }
  return res.text();
}

async function deleteDocument(id: string, confirm = false): Promise<DeleteResult> {
  let res: Response;
  try {
    res = await fetch(`/api/v1/documents/${id}${confirm ? '?confirm=1' : ''}`, {
      method: 'DELETE',
    });
  } catch {
    throw new ApiError(0, 'Glimmer cannot be reached. Check your connection and try again.');
  }
  if (res.status === 204) return { removed: true };
  const data = await res.json().catch(() => null);
  if (res.status === 409)
    return { removed: false, would_remove: data?.would_remove, error: data?.error };
  throw new ApiError(res.status, data?.error ?? `The service answered ${res.status}.`);
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

/** The words to show for a failure: the service's own, which already say what to do. */
export function messageOf(e: unknown): string {
  return e instanceof Error ? e.message : 'Something went wrong. Try again.';
}

/** An upload: the body is the file itself. Errors are read the same way as a JSON call's. */
async function upload<T>(path: string, file: File): Promise<T> {
  let res: Response;
  try {
    // The content type is explicitly binary: a File the OS has no MIME mapping for has an empty type, and fetch
    // then sends no header at all. The name in the query is what tells the box what it is.
    res = await fetch(`/api/v1${path}`, {
      method: 'POST',
      headers: { 'Content-Type': file.type || 'application/octet-stream' },
      body: file,
    });
  } catch {
    throw new ApiError(0, 'Glimmer cannot be reached. Check your connection and try again.');
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error ?? `The service answered ${res.status}.`);
  }
  return data as T;
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'Glimmer cannot be reached. Check your connection and try again.');
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error ?? `The service answered ${res.status}.`);
  }
  return data as T;
}

export const api = {
  listDocuments: (cursor?: string, limit = 50) =>
    call<{ documents: DocumentSummary[]; next_cursor: string | null }>(
      'GET',
      `/documents?limit=${limit}${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`,
    ),
  getDocument: (id: string) => call<Doc>('GET', `/documents/${id}?text=none`),
  addText: (text: string, title?: string) =>
    call<Doc>('POST', '/documents', { text, ...(title ? { title } : {}) }),
  // A file goes up as its own bytes, not as JSON: base64 in a request body costs a third more and the
  // upload bound is already 25 MiB. The name rides in the query so the box knows what it was given, because
  // browsers send application/octet-stream for an epub more often than the right type.
  addFile: (file: File) => upload<Doc>(`/documents?name=${encodeURIComponent(file.name)}`, file),
  // A link is one page, fetched by the box at the moment it is added: the title comes from the page, so there
  // is nothing to send but the address.
  addLink: (url: string) => call<Doc>('POST', '/documents', { url }),
  narrate: (
    id: string,
    opts: {
      voice?: string;
      model?: string;
      route?: 'auto' | 'paid';
      chapter?: number;
      fresh?: boolean;
    } = {},
  ) => call<{ job: Job; created: boolean }>('POST', `/documents/${id}/narrate`, opts),
  getJob: (id: string) => call<Job>('GET', `/jobs/${id}`),
  // What is narrating a document: queued and running only, newest first (#48).
  /** What is queued or running anywhere in the library, newest first: the shelf's one question (#48). */
  libraryJobs: () => call<{ jobs: Job[] }>('GET', '/jobs'),
  activeJobs: (id: string) => call<{ jobs: Job[] }>('GET', `/documents/${id}/jobs`),
  // A stop lands between sentences: every sentence already recorded stays, so asking again reuses it.
  cancelJob: (id: string) => call<{ job: Job }>('POST', `/jobs/${id}/cancel`),
  getTimeline: (id: string, chapter = 0, voice?: string, withText = false) =>
    call<Timeline>(
      'GET',
      `/documents/${id}/timeline?chapter=${chapter}${voice ? `&voice=${encodeURIComponent(voice)}` : ''}${withText ? '&text=1' : ''}`,
    ),
  getNarration: (id: string) =>
    call<{ model: string; voice: string; chapters: ChapterNarration[] }>(
      'GET',
      `/documents/${id}/narration`,
    ),
  getVoices: () => call<{ models: Catalogue[] }>('GET', '/voices'),
  getAppearance: () => call<{ appearance: Look }>('GET', '/appearance'),
  putAppearance: (look: Look) => call<{ appearance: Look }>('PUT', '/appearance', look),
  getDocAppearance: (id: string) => call<DocLook>('GET', `/documents/${id}/appearance`),
  putDocAppearance: (id: string, look: Look) =>
    call<DocLook>('PUT', `/documents/${id}/appearance`, look),
  clearDocAppearance: (id: string) => call<DocLook>('DELETE', `/documents/${id}/appearance`),
  saveProgress: (id: string, chunk: number, word: number) =>
    call<Progress>('PUT', `/documents/${id}/progress`, { chunk, word }),
  getBookmarks: (id: string) =>
    call<{ bookmarks: Bookmark[] }>('GET', `/documents/${id}/bookmarks`),
  addBookmark: (id: string, chunk: number, word: number) =>
    call<Bookmark>('POST', `/documents/${id}/bookmarks`, { chunk, word }),
  deleteBookmark: (bookmarkId: string) => call<void>('DELETE', `/bookmarks/${bookmarkId}`),
  getAnnotations: (id: string) =>
    call<{ annotations: Annotation[] }>('GET', `/documents/${id}/annotations`),
  addAnnotation: (id: string, start: number, end: number, color: MarkColor, note = '') =>
    call<Annotation>('POST', `/documents/${id}/annotations`, { start, end, color, note }),
  patchAnnotation: (annotationId: string, patch: { color?: MarkColor; note?: string }) =>
    call<Annotation>('PATCH', `/annotations/${annotationId}`, patch),
  deleteAnnotation: (annotationId: string) => call<void>('DELETE', `/annotations/${annotationId}`),
  annotationsMarkdown: (id: string) => text(`/documents/${id}/annotations.md`),
  deleteDocument,
  getSystem: () => call<SystemInfo>('GET', '/system'),
  getUpdate: () => call<UpdateState>('GET', '/system/update'),
  checkUpdate: () => call<{ requested: string }>('POST', '/system/update/check', {}),
  applyUpdate: () => call<{ requested: string }>('POST', '/system/update/apply', {}),
};
