import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { describe, it } from 'node:test';
import {
  CACHE_PREFIX,
  SHELL,
  cacheName,
  fallbackCaches,
  precachePaths,
  route,
  staleCaches,
} from './shell.ts';

const worker = readFileSync(new URL('../service-worker/index.ts', import.meta.url), 'utf8');

// The house rule (homelab docs/project-start.md 2.16): the shell is precached and served cache-first, and
// data is never cached. The worker imports these decisions, so pinning them here pins the worker.

describe('the precache list', () => {
  it('holds the shell, every hashed file and every static file, once each', () => {
    const paths = precachePaths(['/_app/immutable/a.js'], ['/favicon.svg', '/_app/immutable/a.js']);
    assert.deepEqual(paths, [SHELL, '/_app/immutable/a.js', '/favicon.svg']);
  });

  it('is versioned by the build, so a release gets a new cache and drops the old one', () => {
    assert.equal(cacheName('build-a'), `${CACHE_PREFIX}build-a`);
    assert.notEqual(cacheName('build-a'), cacheName('build-b'));
  });

  it('activation keeps the previous shell for still-open pages, and drops older ones', () => {
    // caches.keys() is in creation order, so the last other shell is the previous build's.
    const current = cacheName('new');
    const previous = cacheName('previous');
    const oldest = cacheName('oldest');
    assert.deepEqual(staleCaches([oldest, previous, current, 'another-app-cache'], current), [
      oldest,
    ]);
  });

  it('serves a miss from the previous shell, never from a foreign cache', () => {
    assert.deepEqual(
      fallbackCaches(
        ['other-app-cache', cacheName('previous'), cacheName('new')],
        cacheName('new'),
      ),
      [cacheName('previous')],
    );
  });
});

interface Options {
  method?: string;
  navigate?: boolean;
  range?: boolean;
  precached?: string[];
}

function ask(pathname: string, options: Options = {}) {
  return route({
    method: options.method ?? 'GET',
    pathname,
    navigate: options.navigate ?? false,
    range: options.range ?? false,
    precached: new Set(options.precached ?? []),
  });
}

describe('the fetch decision', () => {
  it('serves the shell for any navigation, however deep the route', () => {
    assert.equal(ask('/', { navigate: true }), 'shell');
    assert.equal(ask('/read/42', { navigate: true }), 'shell');
    assert.equal(ask('/settings', { navigate: true, precached: ['/settings'] }), 'shell');
  });

  it('serves the precached build files from the cache', () => {
    assert.equal(ask('/favicon.svg', { precached: ['/favicon.svg'] }), 'asset');
    assert.equal(
      ask('/_app/immutable/chunks/a.js', { precached: ['/_app/immutable/chunks/a.js'] }),
      'asset',
    );
  });

  it('never caches the API, the health probe or the audio vault', () => {
    for (const path of ['/api', '/api/v1/documents', '/healthz', '/audio', '/audio/doc/ch.mp3']) {
      assert.equal(ask(path), 'network', path);
      assert.equal(ask(path, { navigate: true }), 'network', `${path} as a navigation`);
      // Even a future mistake that puts one of them in the precache list cannot turn it into cache-first.
      assert.equal(ask(path, { precached: [path] }), 'network', `${path} if precached`);
    }
  });

  it('sends a chunk this build does not list to the previous cache, not the network', () => {
    // A page still open on the previous build asks for its own hashed chunk, which the new build no longer
    // lists — answering it with 'network' is what made the kept previous cache unreachable.
    const oldChunk = '/_app/immutable/chunks/old-build.js';
    assert.equal(ask(oldChunk), 'previous');
    assert.equal(ask(oldChunk, { precached: ['/_app/immutable/chunks/new-build.js'] }), 'previous');
    // Writes and ranges are still never answered from a cache.
    assert.equal(ask(oldChunk, { method: 'POST' }), 'network');
    assert.equal(ask(oldChunk, { range: true }), 'network');
  });

  it('leaves everything else to the network, including writes, ranges and the version probe', () => {
    assert.equal(ask('/api/v1/documents', { method: 'POST' }), 'network');
    assert.equal(ask('/favicon.svg', { precached: ['/favicon.svg'], method: 'POST' }), 'network');
    assert.equal(ask('/audio/doc/ch.mp3', { range: true }), 'network');
    assert.equal(ask('/service-worker.js'), 'network');
    assert.equal(ask('/_app/version.json'), 'network');
    assert.equal(ask('/read/42'), 'network');
  });
});

describe('the worker wiring', () => {
  it('precaches the build lists and the shell, and never writes a response into a cache', () => {
    assert.match(worker, /\$app\/manifest/, 'the build lists come from the manifest');
    assert.match(worker, /precachePaths\(/, 'the worker builds its list with the tested helper');
    assert.doesNotMatch(worker, /\.put\(/, 'nothing beyond the precache list may be cached');
  });

  it('answers a previous chunk from the older cache before the network', () => {
    assert.match(worker, /decision !== 'previous'/);
    assert.match(worker, /fallbackCaches\(/);
  });
});
