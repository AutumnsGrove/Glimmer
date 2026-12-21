// The three widths the reading pane has, and how wide the text column is in each (mockups/Highlight.dc.html:
// 342 px at the phone, 640 at the iPad, 660 at the laptop). Pure, so the boundaries are tested without a
// browser, and the one place the numbers live.

export type Layout = 'phone' | 'ipad' | 'laptop';

/** The first width that is an iPad, and the first that is a laptop. The media queries in app.css and the
 *  components mirror these two numbers; a change here is a change there.
 *
 *  1280 is the reader's own arithmetic, not the width of the screen the boards were drawn on (#79). The
 *  laptop reader is 280 px of contents, the 660 px text column and 340 px of marks and transport, and those
 *  add up to exactly 1280. Below it the shape has nowhere to go: the text column would fall under its
 *  designed measure, or a rail would have to go. A windowed browser therefore gets the iPad shape, which is
 *  what the 640 px measure is for, and that shape has to be good enough to live in (see settingsDoorFor). */
export const IPAD_FROM = 768;
export const LAPTOP_FROM = 1280;

/** Where the way to Settings is at this width: the phone's floating island, the laptop's icon rail, or a button
 *  in the library's own header (the iPad, which has neither bar nor rail). Every layout has exactly one door, and
 *  a route nobody can open is not done whatever it looks like (homelab docs/project-start.md, and #78). */
export type SettingsDoor = 'nav' | 'rail' | 'header';

export function settingsDoorFor(width: number): SettingsDoor {
  switch (layoutFor(width)) {
    case 'phone':
      return 'nav';
    case 'laptop':
      return 'rail';
    default:
      return 'header';
  }
}

export function layoutFor(width: number): Layout {
  if (width >= LAPTOP_FROM) return 'laptop';
  if (width >= IPAD_FROM) return 'ipad';
  return 'phone';
}

/** The reading column's own width, before the gutters beside it. */
export function measureFor(width: number): number {
  switch (layoutFor(width)) {
    case 'laptop':
      return 660;
    case 'ipad':
      return 640;
    default:
      return 342;
  }
}
