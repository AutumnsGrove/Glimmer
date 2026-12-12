import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { layoutFor, measureFor } from './viewport.ts';

describe('layoutFor', () => {
  it('calls a phone anything narrower than 768', () => {
    for (const w of [0, 390, 767]) assert.equal(layoutFor(w), 'phone', `${w}px`);
  });

  it('calls an iPad from 768 up to but not including 1280, either orientation', () => {
    for (const w of [768, 1024, 1279]) assert.equal(layoutFor(w), 'ipad', `${w}px`);
  });

  it('calls a laptop from 1280', () => {
    for (const w of [1280, 1440, 1920]) assert.equal(layoutFor(w), 'laptop', `${w}px`);
  });
});

describe('measureFor', () => {
  it("gives each width the board's measure", () => {
    assert.equal(measureFor(390), 342);
    assert.equal(measureFor(1024), 640);
    assert.equal(measureFor(1440), 660);
  });

  it('changes measure exactly where the layout changes', () => {
    assert.equal(measureFor(767), measureFor(0));
    assert.equal(measureFor(768), measureFor(1279));
    assert.equal(measureFor(1280), measureFor(1920));
  });
});
