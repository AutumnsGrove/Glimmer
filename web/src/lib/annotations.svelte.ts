// The highlights of the document that is open, shared by the reader (to draw them), the selection menu (to add
// one), the note sheet (to edit one) and the marks list (to show them). Highlights are rows over byte offsets
// (D38); nothing here edits the text.

import { api, messageOf, type Annotation, type MarkColor } from './api.ts';

const LAST_COLOR = 'vesper.markColor';
const COLORS: readonly MarkColor[] = ['sky', 'rose', 'green', 'violet'];

function savedColor(): MarkColor {
  try {
    const v = sessionStorage.getItem(LAST_COLOR);
    if (v === 'sky' || v === 'rose' || v === 'green' || v === 'violet') return v;
  } catch {
    // No session storage: the default still works.
  }
  return 'sky';
}

class Annotations {
  docId = $state<string | null>(null);
  list = $state.raw<Annotation[]>([]);
  ready = $state(false);
  readError = $state('');
  writeError = $state('');
  readonly error = $derived(this.readError || this.writeError);
  /** The last color used in this tab, which Highlight applies again (the board's dot shows it). */
  lastColor = $state<MarkColor>(savedColor());
  #failed: { kind: 'add'; start: number; end: number } | { kind: 'remove'; id: string } | null =
    null;

  async openDoc(id: string) {
    this.docId = id;
    this.list = [];
    this.ready = false;
    this.readError = '';
    this.writeError = '';
    this.#failed = null;
    await this.reload();
  }

  async reload() {
    const id = this.docId;
    if (!id) return;
    try {
      const { annotations } = await api.getAnnotations(id);
      if (this.docId !== id) return;
      this.list = annotations;
      this.readError = '';
      // A write that failed may still have landed; a fresh read showing its result means the message is stale.
      if (this.#failed && this.#settled(this.#failed, annotations)) {
        this.writeError = '';
        this.#failed = null;
      }
    } catch (e) {
      if (this.docId === id) this.readError = messageOf(e);
    } finally {
      if (this.docId === id) this.ready = true;
    }
  }

  #settled(
    failed: { kind: 'add'; start: number; end: number } | { kind: 'remove'; id: string },
    list: readonly Annotation[],
  ): boolean {
    return failed.kind === 'add'
      ? list.some((a) => a.start === failed.start && a.end === failed.end)
      : !list.some((a) => a.id === failed.id);
  }

  /** The last color is remembered for the tab, not the device: it is how she marks right now, not a setting. */
  remember(color: MarkColor) {
    this.lastColor = color;
    try {
      sessionStorage.setItem(LAST_COLOR, color);
    } catch {
      // The color still applies to this highlight.
    }
  }

  async add(
    start: number,
    end: number,
    color: MarkColor,
    note = '',
  ): Promise<Annotation | undefined> {
    const id = this.docId;
    if (!id) return undefined;
    this.writeError = '';
    this.#failed = null;
    try {
      const made = await api.addAnnotation(id, start, end, color, note);
      if (this.docId === id) {
        this.list = [...this.list, made];
        this.remember(color);
      }
      return made;
    } catch (e) {
      if (this.docId === id) {
        this.writeError = messageOf(e);
        this.#failed = { kind: 'add', start, end };
      }
      return undefined;
    }
  }

  async patch(
    id: string,
    patch: { color?: MarkColor; note?: string },
  ): Promise<Annotation | undefined> {
    const doc = this.docId;
    if (!doc) return undefined;
    this.writeError = '';
    this.#failed = null;
    try {
      const updated = await api.patchAnnotation(id, patch);
      if (this.docId === doc) {
        this.list = this.list.map((a) => (a.id === id ? updated : a));
        if (patch.color) this.remember(patch.color);
      }
      return updated;
    } catch (e) {
      if (this.docId === doc) this.writeError = messageOf(e);
      return undefined;
    }
  }

  async remove(id: string) {
    const doc = this.docId;
    if (!doc) return;
    this.writeError = '';
    this.#failed = null;
    try {
      await api.deleteAnnotation(id);
      if (this.docId === doc) this.list = this.list.filter((a) => a.id !== id);
    } catch (e) {
      if (this.docId === doc) {
        this.writeError = messageOf(e);
        this.#failed = { kind: 'remove', id };
      }
    }
  }

  /** The current annotation under a byte range, if one begins exactly there. */
  at(start: number, end: number): Annotation | undefined {
    return this.list.find((a) => a.start === start && a.end === end);
  }

  /** The annotation whose range holds a byte, for tapping a highlight. */
  covering(offset: number): Annotation | undefined {
    return [...this.list]
      .sort((a, b) => b.start - a.start)
      .find((a) => a.start <= offset && offset < a.end);
  }

  closeDoc() {
    this.docId = null;
    this.list = [];
    this.ready = false;
    this.readError = '';
    this.writeError = '';
    this.#failed = null;
  }
}

export const annotations = new Annotations();
export { COLORS };
