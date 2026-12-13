// The bookmarks of the document that is open, shared by the reader's header button, the phone's Marks sheet
// and the laptop's Marks rail. Loading them is one request. A mark's clock lives in its chapter's timeline and
// nowhere else, so the chapters that have a mark are read once, when the list is first shown, and never on a
// render.

import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { api, messageOf, type Bookmark } from './api.ts';
import { writeSettled, type FailedWrite } from './bookmarks.ts';
import type { Word } from './timeline.ts';

class Bookmarks {
  docId = $state<string | null>(null);
  list = $state.raw<Bookmark[]>([]);
  /** True once the first read has answered, so the toggle does not add a second bookmark on a sentence
   *  whose existing one has not arrived yet. A failed read counts: the list says why and the button works. */
  ready = $state(false);
  // A read's failure and a write's failure are kept apart: a reload that succeeds is the newest word on what
  // the service holds, but it says nothing about a bookmark that failed to save while it was in flight.
  readError = $state('');
  writeError = $state('');
  readonly error = $derived(this.readError || this.writeError);
  // What the last failed write was trying to do. A read that shows its intended result means the write
  // actually landed and only its answer was lost, so the message is stale rather than wrong.
  #failed: FailedWrite | null = null;
  // Read timings, per chapter. Missing means "not read yet", not "no timing": a mark in a chapter whose
  // timeline cannot be read keeps its sentence and loses only its clock.
  timings = $state.raw<Map<number, readonly Word[]>>(new SvelteMap());

  async openDoc(id: string) {
    this.docId = id;
    this.list = [];
    this.ready = false;
    this.readError = '';
    this.writeError = '';
    this.#failed = null;
    this.timings = new SvelteMap();
    await this.reload();
  }

  async reload() {
    const id = this.docId;
    if (!id) return;
    try {
      const { bookmarks } = await api.getBookmarks(id);
      if (this.docId !== id) return;
      this.list = bookmarks;
      // A read that succeeded is the newest word on the list: an older read failure is no longer worth
      // showing. A write failure is a different question: it is cleared only when this read already shows
      // the result the write was after, which is what a lost answer looks like.
      this.readError = '';
      if (this.#failed && writeSettled(this.#failed, bookmarks)) {
        this.writeError = '';
        this.#failed = null;
      }
    } catch (e) {
      if (this.docId === id) this.readError = messageOf(e);
    } finally {
      if (this.docId === id) this.ready = true;
    }
  }

  /**
   * Reads the timeline of every chapter that has a mark and is not `skip` (the chapter the player already
   * holds). Called when the list is shown. A failure leaves that chapter's clocks out; the rows still work.
   */
  async readClocks(skip: number, also: Iterable<number> = []) {
    const id = this.docId;
    if (!id) return;
    const want = new SvelteSet(this.list.map((b) => b.chapter));
    for (const chapter of also) want.add(chapter);
    want.delete(skip);
    for (const chapter of want) {
      if (this.timings.has(chapter)) continue;
      try {
        const t = await api.getTimeline(id, chapter);
        if (this.docId !== id) return;
        // A fresh map: $state.raw does not see a mutation.
        const next = new SvelteMap(this.timings);
        next.set(chapter, t.words);
        this.timings = next;
      } catch {
        // A chapter whose timings cannot be read still lists its marks, without a clock.
      }
    }
  }

  /** The bookmark on a sentence, for the header's toggle. */
  on(chunk: number): Bookmark | undefined {
    return this.list.find((b) => b.chunk === chunk);
  }

  /** Adds one at a place and returns it, or leaves the list alone and reports why. */
  async add(chunk: number, word: number): Promise<Bookmark | undefined> {
    const id = this.docId;
    if (!id) return undefined;
    this.writeError = '';
    this.#failed = null;
    try {
      const made = await api.addBookmark(id, chunk, word);
      if (this.docId === id) this.list = [...this.list, made];
      return made;
    } catch (e) {
      if (this.docId === id) {
        this.writeError = messageOf(e);
        this.#failed = { kind: 'add', chunk };
      }
      return undefined;
    }
  }

  async remove(id: string) {
    const doc = this.docId;
    if (!doc) return;
    this.writeError = '';
    this.#failed = null;
    try {
      await api.deleteBookmark(id);
      if (this.docId === doc) this.list = this.list.filter((b) => b.id !== id);
    } catch (e) {
      if (this.docId === doc) {
        this.writeError = messageOf(e);
        this.#failed = { kind: 'remove', id };
      }
    }
  }

  closeDoc() {
    this.docId = null;
    this.list = [];
    this.ready = false;
    this.readError = '';
    this.writeError = '';
    this.#failed = null;
    this.timings = new SvelteMap();
  }
}

export const bookmarks = new Bookmarks();
