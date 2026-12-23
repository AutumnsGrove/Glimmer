// Glimmer's half of the shell cache rule (docs/STANDARDS.md 5, homelab rule 2.16): its cache prefix and the
// paths that are always data. Everything else — the precache list, the fetch decision, the build key, the
// worker itself — is the house package, `@autumnsgrove/shell`, and `shell.test.ts` runs that package's
// conformance kit against this policy, so every app is held to the same cases.
//
// The data paths are Glimmer's own: the API, the audio vault and the health probe. They are refused here even
// if a later change puts one of them in a build list, so nothing she listens to is ever stored or answered from
// a cache.
//
// The conformance kit is deliberately NOT imported here: the worker entry imports this file, and the kit is
// test code — importing it here would ship it inside service-worker.js.

import type { Policy } from '@autumnsgrove/shell';

/** Every cache this app owns shares this prefix, so activation drops only its own old versions. */
export const CACHE_PREFIX = 'glimmer-shell-';

export const policy: Policy = {
  cachePrefix: CACHE_PREFIX,
  dataPaths: ['/api', '/audio', '/healthz'],
};
