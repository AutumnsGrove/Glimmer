import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { describe, it } from 'node:test';

import { shellConformance } from '@autumnsgrove/shell/conformance';
import { CACHE_PREFIX, policy } from './shell.ts';

const worker = readFileSync(new URL('../service-worker/index.ts', import.meta.url), 'utf8');
const viteConfig = readFileSync(new URL('../../vite.config.ts', import.meta.url), 'utf8');

// The house rule (homelab docs/project-start.md 2.16): the shell is precached and served cache-first, and
// data is never cached. The policy and the worker live in the house package (`@autumnsgrove/shell`), and its
// conformance kit is that rule as cases run against Glimmer's own policy — so every app is held to the same
// ones instead of each keeping a hand-typed copy. What is Glimmer's alone stays pinned here: the data paths,
// and the kit 3 wiring that hands the build lists and the shell digest to the factory.

describe('the shell cache', () => {
  for (const { name, fn } of shellConformance(policy)) it(name, fn);

  it('names the API, the audio vault and the health probe as Glimmer data', () => {
    assert.equal(policy.cachePrefix, CACHE_PREFIX);
    assert.deepEqual([...policy.dataPaths].sort(), ['/api', '/audio', '/healthz']);
  });
});

describe('the worker wiring', () => {
  it('hands the kit 3 build lists and the digest to the house factory, and writes no cache of its own', () => {
    assert.match(worker, /\$app\/manifest/, 'the build lists come from the manifest');
    assert.match(worker, /from '\$app\/env'/, 'the version comes from the build');
    assert.match(worker, /shellWorker\(\{/, 'the worker is the house factory');
    assert.doesNotMatch(worker, /\.put\(/, 'nothing beyond the precache list may be cached');
  });

  it('keys the cache by the house digest of the build sources', () => {
    // Without the content digest a release that only touches the shell ships a byte-identical worker, and a
    // source-only release would leave _app/version.json reporting the old app version.
    assert.match(viteConfig, /buildRevision\(webRoot\)/);
    assert.match(viteConfig, /version: \{ name: buildRevision\(webRoot\) \}/);
  });
});
