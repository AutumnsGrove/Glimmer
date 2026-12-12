import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { formatMoney } from './money.ts';

describe('formatMoney', () => {
  it('says nothing for nothing spent', () => {
    assert.equal(formatMoney(0), '');
  });

  it('does not hide a charge under a cent behind "$0.00"', () => {
    assert.equal(formatMoney(1), '<$0.01');
    assert.equal(formatMoney(9_999), '<$0.01');
  });

  it('shows cents for a chapter', () => {
    assert.equal(formatMoney(10_000), '$0.01');
    assert.equal(formatMoney(80_000), '$0.08');
  });

  it('shows a whole book in dollars and cents', () => {
    assert.equal(formatMoney(1_000_000), '$1.00');
    assert.equal(formatMoney(1_020_000), '$1.02');
  });

  it('refuses a number it cannot show', () => {
    assert.equal(formatMoney(Number.NaN), '');
    assert.equal(formatMoney(-5), '');
  });
});
