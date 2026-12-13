// What the Settings screen says about an update, kept out of the component so the words are tested. The
// service reports state (docs/API.md §7); the sentences are the app's own.

import type { UpdateResult, UpdateState } from './api.ts';

/** The one line at the top of the Updates section. */
export function updateHeadline(
  s: Pick<UpdateState, 'configured' | 'available' | 'pending'>,
): string {
  if (!s.configured) return 'Updates are managed on the box.';
  if (s.pending) return 'An update is waiting for the box.';
  if (!s.available) return 'No check has run yet.';
  if (s.available.update_available) return `A newer version is available (${s.available.latest}).`;
  return 'You are on the newest version.';
}

/** Whether the watcher is still checking in. */
export function watcherLine(s: Pick<UpdateState, 'configured' | 'watcher'>): string {
  if (!s.configured) return 'This app has no update folder, so updates are managed on the box.';
  return s.watcher === 'alive'
    ? 'The update watcher is running.'
    : 'The update watcher has not checked in for over 30 minutes.';
}

/** The last run, in the watcher's own detail. */
export function resultLine(r: UpdateResult | null): string {
  if (!r) return 'No update has run yet.';
  const detail = r.detail ? ` ${r.detail}` : '';
  switch (r.status) {
    case 'ok':
      return `The last update succeeded.${detail}`;
    case 'failed':
      return `The last update failed.${detail}`;
    case 'skipped':
      return `The last update was skipped.${detail}`;
    default:
      return r.detail || 'The last update gave an answer this build does not know.';
  }
}
