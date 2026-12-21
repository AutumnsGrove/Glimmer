import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { READING_EMPTY_QUERY, readingTarget, showsReadingNotice } from './navigation.ts';

describe('the Reading tab target', () => {
  it('opens the document last opened, when there is one', () => {
    assert.deepEqual(readingTarget('0123456789abcdef'), {
      kind: 'document',
      id: '0123456789abcdef',
    });
  });

  it('falls back to the library before anything has been opened', () => {
    for (const id of [null, undefined, '', '   ']) {
      assert.deepEqual(readingTarget(id), { kind: 'library' }, JSON.stringify(id));
    }
  });
});

describe('the nothing-open notice', () => {
  it('shows only on the Reading tab asking an empty library', () => {
    assert.equal(showsReadingNotice(new URLSearchParams(READING_EMPTY_QUERY), false), true);
    assert.equal(showsReadingNotice(new URLSearchParams('reading=1'), false), false);
    assert.equal(showsReadingNotice(new URLSearchParams(''), false), false);
  });

  it('goes away once a document is open or remembered, even after Back to the URL', () => {
    assert.equal(showsReadingNotice(new URLSearchParams(READING_EMPTY_QUERY), true), false);
  });
});
