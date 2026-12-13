import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { adoptionFor } from './session.ts';

describe('adoptionFor', () => {
  it('keeps a player already on this document, so returning does not reload or seek', () => {
    assert.equal(adoptionFor('moby', 'moby'), 'keep');
  });

  it('replaces it for another document, or when nothing is open', () => {
    assert.equal(adoptionFor('moby', 'walden'), 'replace');
    assert.equal(adoptionFor(null, 'walden'), 'replace');
    assert.equal(adoptionFor('', 'walden'), 'replace');
  });
});
