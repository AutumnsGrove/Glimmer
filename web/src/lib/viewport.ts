// The three widths the reading pane has, and how wide the text column is in each (mockups/Highlight.dc.html:
// 342 px at the phone, 640 at the iPad, 660 at the laptop). Pure, so the boundaries are tested without a
// browser, and the one place the numbers live.

export type Layout = 'phone' | 'ipad' | 'laptop';

/** The first width that is an iPad, and the first that is a laptop. The media queries in app.css and the
 *  components mirror these two numbers; a change here is a change there. */
export const IPAD_FROM = 768;
export const LAPTOP_FROM = 1280;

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
