// Where the shell's Reading tab goes (D62). Reading is always present and opens the document she last opened;
// with nothing ever opened it opens the library with a line saying so, rather than vanishing or going blank.

export type ReadingTarget = { kind: 'document'; id: string } | { kind: 'library' };

/** The query that asks the library to say nothing is open yet. */
export const READING_EMPTY_QUERY = 'reading=none';

export function readingTarget(lastId: string | null | undefined): ReadingTarget {
  const id = (lastId ?? '').trim();
  return id ? { kind: 'document', id } : { kind: 'library' };
}

/** The notice only belongs on a library with nothing open, even after Back to a stale reading=none URL. */
export function showsReadingNotice(
  search: { get(name: string): string | null },
  hasDocument: boolean,
): boolean {
  return !hasDocument && search.get('reading') === 'none';
}
