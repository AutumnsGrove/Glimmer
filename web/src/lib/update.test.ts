import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { checkedAgo, resultLine, updateHeadline, watcherLine } from './update.ts';

describe('updateHeadline', () => {
  it('says updates are managed on the box when there is no folder', () => {
    assert.equal(
      updateHeadline({ configured: false, available: null, pending: false }),
      'Updates are managed on the box.',
    );
  });
  it('says there is no answer, then which one, then that a run is waiting', () => {
    assert.equal(
      updateHeadline({ configured: true, available: null, pending: false }),
      'No check has run yet.',
    );
    assert.equal(
      updateHeadline({
        configured: true,
        pending: false,
        available: {
          current: 'a',
          latest: 'b',
          latest_digest: '',
          checked_at: '',
          update_available: true,
        },
      }),
      'A newer version is ready.',
    );
    assert.equal(
      updateHeadline({
        configured: true,
        pending: false,
        available: {
          current: 'a',
          latest: 'a',
          latest_digest: '',
          checked_at: '',
          update_available: false,
        },
      }),
      'You are on the newest version.',
    );
    assert.equal(
      updateHeadline({ configured: true, available: null, pending: true }),
      'An update is waiting for the box.',
    );
  });
});

describe('checkedAgo', () => {
  const now = new Date('2026-12-21T12:00:00.000Z');

  it('says how long ago the check ran, in the right unit', () => {
    assert.equal(checkedAgo('2026-12-21T11:59:40.000Z', now), 'Checked just now.');
    assert.equal(checkedAgo('2026-12-21T11:59:00.000Z', now), 'Checked 1 minute ago.');
    assert.equal(checkedAgo('2026-12-21T11:48:00.000Z', now), 'Checked 12 minutes ago.');
    assert.equal(checkedAgo('2026-12-21T11:00:00.000Z', now), 'Checked 1 hour ago.');
    assert.equal(checkedAgo('2026-12-21T09:00:00.000Z', now), 'Checked 3 hours ago.');
    assert.equal(checkedAgo('2026-12-20T12:00:00.000Z', now), 'Checked 1 day ago.');
    assert.equal(checkedAgo('2026-12-18T12:00:00.000Z', now), 'Checked 3 days ago.');
  });

  it('says nothing for an empty or unreadable stamp', () => {
    assert.equal(checkedAgo('', now), '');
    assert.equal(checkedAgo('yesterday', now), '');
  });
});

describe('watcherLine', () => {
  it('tells an alive watcher from a silent one, and an unconfigured app from both', () => {
    assert.equal(
      watcherLine({ configured: false, watcher: 'silent' }),
      'This app has no update folder, so updates are managed on the box.',
    );
    assert.equal(
      watcherLine({ configured: true, watcher: 'alive' }),
      'The update watcher is running.',
    );
    assert.equal(
      watcherLine({ configured: true, watcher: 'silent' }),
      'The update watcher has not checked in for over 30 minutes.',
    );
  });
});

describe('resultLine', () => {
  it('puts the watcher detail after the outcome, and handles none', () => {
    assert.equal(resultLine(null), 'No update has run yet.');
    assert.equal(
      resultLine({ status: 'ok', detail: 'updated to r13', target: '', finished_at: '' }),
      'The last update succeeded. updated to r13',
    );
    assert.equal(
      resultLine({
        status: 'failed',
        detail: 'never reported healthy',
        target: '',
        finished_at: '',
      }),
      'The last update failed. never reported healthy',
    );
    assert.equal(
      resultLine({ status: 'skipped', detail: '', target: '', finished_at: '' }),
      'The last update was skipped.',
    );
  });
});
