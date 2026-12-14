// The window's width as state. The reading page renders the laptop's rails only when this says laptop, rather
// than drawing them everywhere and hiding them with CSS: hidden rails would still fetch a chapter list on a
// phone, and a resize would have to keep their scroll position for a screen nobody is looking at.

import { layoutFor, measureFor, settingsDoorFor, type SettingsDoor } from './viewport.ts';

// Read at import, not on mount, so the first paint is already at the right width instead of drawing the phone
// layout and then jumping. The app is client-only (src/routes/+layout.ts), so there is a window by the time
// this runs; the guard is for the checks that import the module without one.
const start = typeof window === 'undefined' ? 0 : window.innerWidth;

class Viewport {
  width = $state(start);
  layout = $derived(layoutFor(this.width));
  /** The text column in CSS px, for the reader's own width. */
  measure = $derived(measureFor(this.width));
  /** Where the way to Settings is at this width, so both places that can draw a door ask one function (#78). */
  settingsDoor: SettingsDoor = $derived(settingsDoorFor(this.width));

  /** Follow the window while a page needs it. Returns the cleanup. */
  watch(): () => void {
    const on = () => {
      this.width = window.innerWidth;
    };
    // Read it now as well as on each change: this is one singleton for the tab, so a window resized while
    // another page was open has already moved, and no event is coming to say so.
    on();
    window.addEventListener('resize', on);
    window.addEventListener('orientationchange', on);
    return () => {
      window.removeEventListener('resize', on);
      window.removeEventListener('orientationchange', on);
    };
  }
}

export const viewport = new Viewport();
