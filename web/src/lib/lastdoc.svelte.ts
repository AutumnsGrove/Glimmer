// The document the shell's Reading tab opens (D62): the one she last loaded, remembered across reloads so the
// tab always has somewhere to go. Focus mode belongs to the tab and the look belongs to the server; this is
// navigation memory, and storage being blocked only costs the memory, never the route.

const KEY = 'glimmer.last-document';

class LastDocument {
  id = $state('');

  /** Read this device's last document. Called on mount, so nothing touches storage during the static build. */
  load() {
    try {
      this.id = localStorage.getItem(KEY) ?? '';
    } catch {
      this.id = '';
    }
  }

  remember(id: string) {
    if (!id || id === this.id) return;
    this.id = id;
    try {
      localStorage.setItem(KEY, id);
    } catch {
      // As above: remembering is a convenience, not the route itself.
    }
  }

  /** A document that was deleted or could not load must not keep Reading pointing at it. */
  forget(id: string) {
    if (!id || id !== this.id) return;
    this.id = '';
    try {
      localStorage.removeItem(KEY);
    } catch {
      // As above: forgetting is a convenience, not the route itself.
    }
  }
}

export const lastDocument = new LastDocument();
