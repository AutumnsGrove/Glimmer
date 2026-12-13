// The four highlight colors, which are their own thing and do not change with the pill color. Kept in one
// place so the reader, the menu and the marks list agree on what "Rose" looks like.

import type { MarkColor } from './api.ts';

export const MARK_COLORS: readonly MarkColor[] = ['sky', 'rose', 'green', 'violet'];

export const MARK_NAME: Record<MarkColor, string> = {
  sky: 'Sky',
  rose: 'Rose',
  green: 'Green',
  violet: 'Violet',
};

export const MARK_HEX: Record<MarkColor, string> = {
  sky: '#6cb4ff',
  rose: '#f27bb0',
  green: '#7bd88f',
  violet: '#b197fc',
};

/** The tint behind a marked run, the board's 26 percent. */
export function tint(color: MarkColor | undefined, alpha = 0.26): string {
  const hex = color ? MARK_HEX[color] : '#6cb4ff';
  const r = parseInt(hex.slice(1, 3), 16);
  const g = parseInt(hex.slice(3, 5), 16);
  const b = parseInt(hex.slice(5, 7), 16);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/** The solid line under a marked run. */
export function line(color: MarkColor | undefined): string {
  return color ? MARK_HEX[color] : '#6cb4ff';
}
