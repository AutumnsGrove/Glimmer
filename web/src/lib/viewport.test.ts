import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { IPAD_FROM, LAPTOP_FROM, layoutFor, measureFor, settingsDoorFor } from './viewport.ts';

describe('layoutFor', () => {
  it('calls a phone anything narrower than 768', () => {
    for (const w of [0, 390, 767]) assert.equal(layoutFor(w), 'phone', `${w}px`);
  });

  it('calls an iPad from 768 up to but not including 1280, either orientation', () => {
    for (const w of [768, 1024, 1198, 1279]) assert.equal(layoutFor(w), 'ipad', `${w}px`);
  });

  it('calls a laptop from 1280', () => {
    for (const w of [1280, 1440, 1920]) assert.equal(layoutFor(w), 'laptop', `${w}px`);
  });

  it('agrees with itself on both sides of every boundary', () => {
    // A real window sits one pixel under a breakpoint as often as on it (#79), so both sides are pinned rather
    // than only the pretty widths the boards were drawn at.
    for (const from of [IPAD_FROM, LAPTOP_FROM]) {
      assert.notEqual(layoutFor(from - 1), layoutFor(from), `the boundary at ${from}px is not one`);
    }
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

  it('is the laptop reader arithmetic below the laptop boundary', () => {
    // 280 px of contents, the text column and 340 px of marks and transport: the reason LAPTOP_FROM is 1280.
    assert.equal(280 + measureFor(LAPTOP_FROM) + 340, LAPTOP_FROM);
  });
});

describe('settingsDoorFor', () => {
  it('gives every width the door its layout draws', () => {
    // The failure this is here for is #78: /settings worked and nothing linked to it above the phone, so the
    // door and the chrome that holds it have to be the same decision, not two that happen to agree today.
    for (const w of [0, 320, 390, 767, 768, 1024, 1198, 1279, 1280, 1440, 2560]) {
      const want = layoutFor(w) === 'phone' ? 'nav' : layoutFor(w) === 'laptop' ? 'rail' : 'header';
      assert.equal(settingsDoorFor(w), want, `${w}px`);
    }
  });

  it('puts the door where that shape draws it: island, header or rail', () => {
    assert.equal(settingsDoorFor(390), 'nav');
    assert.equal(settingsDoorFor(768), 'header');
    assert.equal(settingsDoorFor(1198), 'header');
    assert.equal(settingsDoorFor(1440), 'rail');
  });

  it('changes door exactly where the layout changes', () => {
    assert.notEqual(settingsDoorFor(767), settingsDoorFor(768));
    assert.notEqual(settingsDoorFor(1279), settingsDoorFor(1280));
  });
});
