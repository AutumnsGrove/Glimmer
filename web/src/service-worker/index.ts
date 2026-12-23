/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />

// The shell-caching worker (docs/STANDARDS.md 5, homelab rule 2.16). All of it is the house package: the
// precache list, the cache-first fetch decision, the kept previous build, the cache reads that pass
// `ignoreVary` and the install/activate/fetch wiring live in `@autumnsgrove/shell`. What stays here is the one
// thing that is Glimmer's own — the kit 3 imports that hand over this build's file lists and its digest
// (vite.config.ts makes `version` the content digest of app.html and static/, so a release that only touches
// those still turns the cache over). The shell is the static fallback `index.html` at `/`, which is in neither
// build list, so the package adds it by hand.

import { version } from '$app/env';
import { assets, immutable } from '$app/manifest';
import { shellWorker } from '@autumnsgrove/shell';
import { policy } from '../lib/shell.ts';

shellWorker({ ...policy, version, immutable, assets });
