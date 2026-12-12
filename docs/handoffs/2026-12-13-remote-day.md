# 2026-12-13: the remote day

A runbook for one long, unattended session in a remote runner. Autumn is driving and cannot answer
anything, so every question this file can anticipate is answered here, and every one it cannot is a judge
call you make, do, and write down.

You may open several branches and several pull requests. You may merge your own pull requests under §4.
You are expected to finish the queue in §3 in order and leave `main` green and the tree clean.

**Read in this order:** this file, then `AGENTS.md`, then `PLAN.md` (which wins over every other document),
then `docs/handoffs/2026-12-11-night-session.md` §4 and §U3–U7, which is the full brief for today's queue.
`~/Documents/CLAUDE.md` does not apply here; that is Autumn's laptop.

---

## 1. Setup, before the first line of code

1. **Identity.** Commit as her, so the work is hers on GitHub:

   ```bash
   git config user.name "Autumn Brown"
   git config user.email "autumn@grove.place"
   git config --global user.name "Autumn Brown"
   git config --global user.email "autumn@grove.place"
   git config --global init.defaultBranch main
   ```

   Every commit must carry that author and committer. Never commit as the runner, never set a second
   identity for a single commit.

2. **GitHub auth.** `gh auth status` must show her account (`AutumnsGrove`). If it shows anything else,
   stop and say so in the day report: do not push or merge with another identity.

3. **Toolchain.** `make check` needs Go 1.27.4 (from `go.mod`), Node 26, pnpm 10.32.1, `gofumpt` (0.12.0, or
   it falls back to `go run`), `staticcheck` 0.8.2 and `golangci-lint` 2.15.0 on `PATH`, plus a C compiler
   for `-race`. Node 25 and later ship no corepack, so install pnpm by its pinned version:

   ```bash
   npm i -g pnpm@10.32.1
   go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
   go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
   cd web && pnpm install --frozen-lockfile
   ```

   If a piece cannot be installed, say which in the report and let CI be the judge for that piece. Do not
   silently drop a check from `make check` and do not edit the Makefile to make it pass.

4. **Baseline.** `git checkout main && git pull --ff-only && make check` must be green before you change
   anything. If it is not, stop and write the report: a red `main` is the day's first job, not something to
   work around.

5. **Recon.** The repository may have moved past this file: another session was landing work while it was
   written (#53 a player fix, #54 chapter costs, which took D36). Before the first slice, read

   ```bash
   git log --oneline -10
   grep -n 'D[0-9]* —' PLAN.md | tail -3      # the next free decision number
   gh pr list                                  # anything open is someone else's; leave it alone
   ```

   and believe the repository, not a number in this file. If an open pull request already does part of a
   slice, work around it; do not duplicate it, rebase it or push to it.

6. **Scratch space.** Throwaway scripts, fixtures and screenshots go in `/tmp` (or another scratch directory).
   Nothing temporary is ever committed, and `web/build/` is never committed.

---

## 2. The contract

**You may, without asking:** create branches, commit, push, open pull requests, merge your own pull
requests under §4, change code, tests, docs, `PLAN.md`, `mockups/`, run anything in `make`, install
tooling, use headless Chromium, and make judge calls where this file or the brief is silent.

**You may not:** push or commit to `main` directly; force-push; rewrite published history; merge anyone
else's pull request; approve a pull request; push to or rebase a branch you did not create; change GitHub
repository settings, branch protection, secrets or workflows; install a runtime dependency in the frontend
or backend that is not already in the module or `package.json`; or add a third-party font, icon or script at
runtime (`AGENTS.md`).

**Another session may be in this repository at the same time.** It was on 2026-12-12, landing #53 and #54
while this file was written. Pull `main` before each slice and read what landed; if it already does part of
yours, adapt to it and say so, rather than duplicating or undoing it.

**Never, at all:**

- **The potato.** It is mid-job on `r217.8014822`: do not ssh to it, do not run the update watcher, do not
  recreate containers, do not `git pull` its checkout. U6 changes `docker-compose.yml` in this repo only.
- **Secrets.** No key, token or password in the repo, a log, a fixture, a test, a commit message or the
  report. No `.env` ever.
- **Money.** Do not run a paid model. There is no OpenRouter key in this environment and do not look for
  one; the paid fallback is a live check for Autumn.
- **Tests that lie.** Do not skip, disable or quarantine a test to get green, and never `--no-verify`.

**A red `main` blocks the queue.** If a merge turns `main` red, drop everything, fix it in its own pull
request, merge that, and only then carry on. Never leave `main` red to keep the schedule.

---

## 3. The queue

`main` at the start of the day is whatever `git log --oneline -5` says, not a SHA written here. When this
was written it was #52 (the wide reader) and #53 (a player fix, see U5) plus this file. Each slice below is
one branch off the current `main`, one pull request, and **merges before the next one starts**. Branch names
are given; do not improvise. Tick this table as you go, in the day report:

| # | Slice | Branch | Decision | State |
|---|---|---|---|---|
| 1 | The shelf on a laptop, and deleting | `feat/the-shelf-on-a-laptop` | next free | |
| 2 | Bookmarks | `feat/bookmarks-in-the-margin` | next free | |
| 3 | A player that outlives the screen | `feat/a-player-that-outlives-the-screen` | next free | |
| 4 | Settings and the update handshake | `feat/settings-and-the-update` | next free | |
| 5 | The audit | `feat/the-audit` | none | |
| extra | Only if all five are merged: S5, the vault cold fetch | `feat/the-cold-fetch` | next free | |

The night brief labels these D36 to D39. That was true when it was written and is not any more: D36 went to
#54. Take the next free number from `PLAN.md` each time, in order, and write the numbers you used in the
report.

For each slice, read its section in `docs/handoffs/2026-12-11-night-session.md` before you start. That
brief is the detail; this file is the order, the gates and the exits. The brief's `ui/*` branch names are
from before this day's naming; use the names in the table.

### U3. The shelf on a laptop, and deleting

- Branch: `feat/the-shelf-on-a-laptop`
- Brief: §U3. Mockup: `mockups/LibraryLaptop.dc.html`, preview `mockups/previews/library-laptop.png`.
- The work: at 1280 and up the library is a list plus a detail panel. The panel shows the cover, title,
  source, chapter count, "audio when finished" where the API knows it (omit a line the API cannot fill, never
  invent a duration), "N% read" from `progress`, "Resume at chapter N", the chapter list with each chapter's
  narration state, "Narrate the rest in <voice>", "Re-narrate" and "Delete…".
- Chapter states come from `GET /documents/{id}/narration` for the selected document only, never for every
  row of the list.
- **Re-narrate** posts `narrate` with the document's own voice. Audio is content-addressed, so anything
  already recorded finishes at once (D10): say that in one plain line under the button. If the board
  over-promises, fix the board in this pull request.
- **Delete…** is the first destructive control in the UI. `DELETE /api/v1/documents/{id}` without `confirm`
  answers `409` with `would_remove`; the dialog says it in plain words using those numbers (sentences and
  words, thousands separators, singular and plural, and a zero case); only the confirm button sends
  `?confirm=1`; cancel has the initial focus. On phones the same dialog is reached from a per-row action.
  Audio is never removed by delete (D32), so there is no "remove audio from this device" control: it is S5,
  and if the board draws one, remove it from the board and re-render the still.
- Record the next free decision number, noting that it closes D32's gap.
- Tests: the confirmation's wording from `would_remove` (singular, plural, separators, zero words) in
  TypeScript; the handler tests for the 409 exist, add one only if the contract changes.
- Done when §5's gates pass.

### U4. Bookmarks

- Branch: `feat/bookmarks-in-the-margin`
- Brief: §U4.
- API (`internal/serve/api.go`, `internal/store`): `GET /api/v1/documents/{id}/bookmarks`,
  `POST /api/v1/documents/{id}/bookmarks` (`{chunk, word, note?}`, `201`, bounded note, `404` for a sentence
  the document does not have, same shape as `progress`), and `DELETE /api/v1/bookmarks/{id}`. A bookmark
  that resolves to a sentence the document no longer has is not an error. Handler tests for every status
  code. The `bookmarks` table already exists. `docs/API.md` stops at §6 today: write these as its **§5b**,
  beside `progress` and `appearance`, in the file's existing style, in this pull request.
- UI: a header button toggles a bookmark at the current word; a list in the laptop's rail and the phone's
  contents sheet; tapping one seeks there (same path as tapping a word) and may change chapter; a mark in
  the text margin is nice, never carried by colour alone and never a layout shift.
- `note` stays empty. Do not build a notes editor; say so in the pull request.
- **The bookmark list is not drawn**, so this slice includes a board: copy the nearest board's structure,
  add it to `mockups/`, `canvas.json` and the README table, and render the preview (§6).
- Record the next free decision number.
- Tests: the pure sort-and-label function in TypeScript; the store round trip, ordering, and
  delete-cascades-with-its-document in Go.

### U5. A player that outlives the screen, the mini player, and navigation

- Branch: `feat/a-player-that-outlives-the-screen`
- Brief: §U5. Mockups: `Library.dc.html` and `Main.dc.html` for the mini player and the bottom nav.
- This is the riskiest slice: it moves ownership of the audio element out of `routes/read/[id]`. Hoist the
  `Player` into a module-level or layout-level instance the reader adopts. Audio stays one `<audio>` element
  driven by the player, never Web Audio, so the lock screen and media keys keep working. Set
  `navigator.mediaSession` metadata (title, chapter) and the play, pause, previous and next sentence
  handlers.
- Mini player on the library (and settings, once U6 exists): title, chapter, play/pause, a thin progress
  line, tap to return to the reader; hidden on the reader; 44 px targets; bottom padding so it never covers
  the last row. Bottom navigation on phones: Library, the current reading when one is loaded, Settings. If
  U6 slips, the nav has two items; do not draw a nav item for a screen that does not exist.
- Preserve and check in a browser: leaving the reader mid-sentence keeps playing; returning shows the same
  word without a seek; opening a different document saves the first document's position before the swap;
  finishing a chapter still advances (D31); the resume prompt still works after a reload.
- `Player.destroy()` on replace and on the final close, not on a route change.
- **Do not regress #53.** A chapter that is still recording gets a new audio URL every time a sentence lands;
  the player takes the newer file up when the loaded one is drained, or when a seek lands past its end, and
  not before, or the audio restarts a word in (#47). The rule is pure and tested in `web/src/lib/audio.ts`
  (`drained`, `takesUpNow`, `afterFileEnds`, `needsNewerFile`). Moving the player keeps those and their
  tests as they are.
- Record the next free decision number.
- Tests: the swap logic (save before replace, no double destroy) as far as it separates from the `Audio`
  element; the rest is a browser check, written up in the pull request the way the pause fix was (#45).

### U6. Settings and the app side of the update handshake

- Branch: `feat/settings-and-the-update`
- Brief: §U6. Needs its own board: Settings is not drawn.
- The app's half of D20, exactly as §U6 lists: it may write `update-signal/check` or
  `update-signal/requested` containing the single word `latest`, and read `available.json`, `result` and
  `heartbeat`. It never calls GHCR, never touches Docker, never writes anything else into that folder.
  Atomic writes (temporary file, then rename). Endpoints (its own `docs/API.md` **§7**, which does not
  exist yet and is written here) `GET /api/v1/system`, `GET /api/v1/system/update`
  (with `watcher: alive | silent`, silent older than 30 minutes), `POST /api/v1/system/update/check`,
  `POST /api/v1/system/update/apply` (`409` while a run is pending, `503` with what to do when the
  directory is missing). **Strip control characters from anything read from those files before it goes into
  JSON**: a tab in Docker's log once broke `result` (`AGENTS.md`, traps).
- `VESPER_SIGNAL_DIR` (empty means "not configured", and the screen says updates are managed from the box),
  the `./update-signal:/update-signal` mount and the variable in `docker-compose.yml` in the same commit
  that first reads them, `docs/INSTALL.md` and `docs/UPDATE.md` §8 updated, container still `read_only`.
- **The pull request must say that the potato needs a `git pull` in `~/Vesper` before its next update**,
  because the watcher changes the image and not the compose file. Do not do it yourself.
- Record the next free decision number.
- Tests: Go handler tests with a temp directory for every path (check, apply, 409, missing directory, a
  control character in `available.json`, a stale heartbeat), plus the TypeScript for the "update
  available" wording.

### U7. Audit

- Branch: `feat/the-audit`
- Brief: §U7. No new features. Every screen and sheet, at 390, 1024 and 1440, with reduced motion on and
  off, in a headless browser: the 44 px sweep on every state including each sheet, the delete dialog, the
  bookmark list and Settings; keyboard only, with visible focus rings and focus trapped in each `<dialog>`;
  `axe-core` through Playwright as a throwaway script, never a repo dependency, zero serious or critical
  violations; 200% text zoom and a 320 px viewport with nothing clipped or overlapped; and a read-through
  of every user-visible string for the copy rules (no em dashes, no emojis, second person, present tense).
- Fix what fails in this pull request. It may be many small fixes; that is fine, it is one slice.

### If the queue is done and there is still day

There is one independent item worth doing, off `main` and unrelated to the UI stack: **S5, the vault cold
fetch**. A missing segment file is still a 503 that says the fetch is not built; R2 has the copies (D22).
Read `PLAN.md` §S5 and the night brief's §5 before starting. Do not start it unless U3–U7 are all merged,
and say in its pull request that it is outside the day's queue.

---

## 4. The loop for every slice

```bash
git checkout main && git pull --ff-only
git checkout -b <branch>
# work, committing as you go, one logical change per commit, conventional commits
make check                     # before every push, not only before the PR
git push -u origin <branch>
gh pr create --base main --title "<the commit subject style>" --body-file /tmp/pr-body.md
```

- Commit subjects: lowercase type and scope, imperative, present tense, under 50 characters, no full stop.
  One branch, one pull request, small commits inside it. A pull request over about 600 changed lines
  (not counting tests, `web/pnpm-lock.yaml` and `mockups/`) is two pull requests.
- The pull request body mirrors the repository's own recent merged PRs
  (`gh api repos/AutumnsGrove/Vesper/pulls?state=closed&per_page=5`): what it is, what it is not, the
  mockup frames it matches or the deviation and the mockup change that goes with it, how it was checked
  (commands, widths looked at), the decision number it added, and a line for anything that could not be
  checked here. No `@` names, no issue-closing keywords.
- A new decision is appended to `PLAN.md` in the pull request that makes it, in the existing style
  (`D37 — ...`) and **immediately after** the previous one. The next free number is whatever
  `grep -n 'D[0-9]* —' PLAN.md | tail -1` says plus one: D36 was taken by the cost display while this file
  was being written, so do not copy the brief's numbers.
- Update `PLAN.md`'s status rows in the pull request that makes them true: S1 (delete, bookmarks, the mini
  player), S3 (the library's screen), S5 only if you did it.

**Review.** If your harness has `subscribe_pr_activity`, subscribe to the pull request once it is up and end
your turn; CI results and the review arrive as their own turns. If it does not, use
`gh pr checks <n> --watch` once per pull request; that is the only polling allowed. pi-review has found a
real bug in every round of this work: read each finding against the code before you change anything, fix
what is right, reply when you decline and say why, then resolve the thread.

```bash
# the threads, their ids, and whether they are resolved
gh api graphql -f query='query { repository(owner:"AutumnsGrove", name:"Vesper") { pullRequest(number:N) {
  reviewThreads(first:30) { nodes { id isResolved comments(first:1) { nodes { databaseId body } } } } } } }'
# reply to an inline comment
gh api repos/AutumnsGrove/Vesper/pulls/N/comments/<databaseId>/replies -f body='...'
# resolve a thread, after it is addressed
gh api graphql -f query='mutation { resolveReviewThread(input:{threadId:"PRRT_..."}) { thread { isResolved } } }'
```

**Merge.** You may merge your own pull request, and only when all of these hold:

1. every check on the current head is green (`gh pr checks N`), and the head has not changed since;
2. every pi-review thread is answered and resolved;
3. pi-review has posted for that head. If CI has been green for 30 minutes and no review has arrived, merge
   anyway and say in a comment that the review did not arrive;
4. `make check` was green on that head locally.

```bash
gh pr merge N --merge          # merge commit, never squash (squash is disabled on this repo)
git checkout main && git pull --ff-only
git log --oneline -1           # the merge commit, not your branch tip
```

Then confirm CI on `main` is green before starting the next branch. A merged slice is not a finished slice
while `main` is red.

---

## 5. Verifying a UI slice in this environment

There is **no voice box and no tailnet here**, so the "narrated with the real voice box" gate in
`docs/handoffs/2026-12-11-night-session.md` §4.2 item 6 cannot be met today. Use fixtures for the browser
work and list "real voice box, real device look" as Autumn's check in the pull request and the report.
Everything else in §4.2 applies.

An item is done when: `make check` is green; it matches its mockup at the widths that frame covers, looked
at in a browser against `mockups/previews/*.png`; every control is at least 44 by 44 in every state built;
state is never colour alone and `prefers-reduced-motion` turns the auto-scroll into a jump; logic worth
naming lives in a `.ts` file with a test beside it; and the copy rules hold (grep the diff for `—`, `–`
as a dash, emoji-shaped characters).

The setup that works, without a database or a service:

```bash
cd web && pnpm run build          # writes web/build
# serve web/build with an SPA fallback from a throwaway script in /tmp
# then, in Playwright, intercept the API and the audio
```

```js
await page.route('**/api/v1/**', async (route) => {
  const url = new URL(route.request().url());
  const data = fixture(url.pathname.replace('/api/v1', '')); // your JSON, per path
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(data ?? {}) });
});
await page.route('**/silence.wav', (r) =>
  r.fulfill({ status: 200, contentType: 'audio/wav', body: wav(240) }), // a generated silent WAV
);
await page.goto('http://127.0.0.1:8199/read/moby');
await page.waitForSelector('article.reader');
```

Fixtures worth having: a `Doc` with several chapters and a `progress`, a `Timeline` whose words are byte
offsets in the text with `[start, end, startMs, endMs, chunk, index]` tuples, `narration` chapters, the
`appearance` look (`{pill, typeface, text_size, line_height}`), and one `Catalogue`. Screenshot at 390×844,
1024×768 and 1440×900 at `deviceScaleFactor: 1`, press `Space` once so a word is highlighted, and run the
44 px sweep in the same script:

```js
const small = await page.evaluate(() =>
  [...document.querySelectorAll('button, a, input, [role=slider], summary')]
    .map((el) => ({ el, r: el.getBoundingClientRect() }))
    .filter(({ r }) => r.width > 0 && (r.width < 44 || r.height < 44))
    .map(({ el, r }) => `${el.tagName} ${el.getAttribute('aria-label') ?? el.textContent.trim()} ${r.width}×${r.height}`),
);
```

Run it with each sheet, dialog and menu open. Then **look at the screenshots** with the image reader next to
`mockups/previews/*.png`. Reading the CSS instead is how a layout bug ships.

---

## 6. Changing a mockup, and rendering a still

The boards are Design Component pages and need the canvas runtime, which is not committed. You can edit them
as text, and render a still without the runtime, the way `mockups/README.md` describes. The exact
transformation that works:

1. Read the board, remove `<script src="./support.js"></script>`, the `<x-dc>` / `</x-dc>` and
   `<helmet>` / `</helmet>` tags, and the whole `<script type="text/x-dc" ...>...</script>` block.
2. Replace `{{pillVars}}` with the Amber row:
   `--pill:#F5B94E;--acc:#F5B94E;--onpill:#16131E;--onacc:#16131E;--band:rgba(245,185,78,.22);`
3. `page.setContent(html, { waitUntil: 'networkidle' })`, await `document.fonts.ready`, wait 500 ms, then
   screenshot at the board's own size from `mockups/canvas.json` (1440×900, 1024×768, 390×844), scale 1.
   The Google Fonts in the board are fine for a still: it is a design image, not the app.

Write the preview to `mockups/previews/<name>.png`, add the board to `mockups/canvas.json` and the README
table. If a still will not render cleanly in 20 minutes, commit the board without a preview and write
"preview not rendered" in the pull request. Never skip the board: the mockup and the code do not drift.

A deviation from a board is fixed in the board, in the same pull request, with the still rendered again.
Two such fixes already landed (#52): the speed row shows the player's six rates, and the laptop reader no
longer draws a bookmark button.

---

## 7. Timeboxing, and how to stop

Estimates: U3 and U4 about 2.5 hours each, U5 about 3, U6 about 3, U7 about 1.5, plus a review round each.
The session is long but finite, and this runner cannot ask what to do at the end of it.

- **Finish what you start.** If a slice passes its estimate by half, finish it and stop the queue rather
  than leaving two half-done. Two merged slices and a clean `main` is a good day; four half-built branches
  is a bad one.
- **Do not start U6 if you do not believe you can finish it and get it merged**, because a settings screen
  with no handshake behind it is worse than none.
- **Never leave the tree dirty.** Everything is committed, `git status` is empty, and no temporary file or
  screenshot is in the repo, even if you have to push a branch and stop.
- **If a slice must stop mid-way**: commit what is coherent, push the branch, and open a **draft** pull
  request that says exactly where it stopped and what is left. Do not merge it. Say so in the report.
- **If the day ends with work in flight**, write `docs/handoffs/2026-12-13-night.md` as a pickup point for
  the next session: the branch, its last commit, what is done, what is not, and the next three things.
  Commit it in the final pull request.

---

## 8. What to leave behind

Keep a scratch list in `/tmp/today.md` from the first merge: branch, pull request number, merge SHA, and
anything you had to decide alone. The report at the end is written from it, not from memory.

One pull request at the end, `docs/handoffs/2026-12-13-day-report.md`, merged: the pull requests in merge
order, the judge calls you made alone and why, what you could not check here (the real voice box, a real
iPad look, the potato), the state of `PLAN.md`'s status rows, what is left of the queue, and the next three
things to do. That is the thing Autumn reads first when she is back at a keyboard.

Also in that pull request: any `PLAN.md` status row that is now true but was not updated by its own slice,
and the night handoff if there is work in flight. Then confirm `main` is green and stop.

---

## 9. Traps

- **Refactoring a guard is how a guard is lost.** #45's pause regression came from widening a resume
  predicate while tidying it. Keep the exact predicate and give it a pure function with a test.
- **A growing chapter is not a reason to reload the audio.** The poll that sees more sentences ready must go
  through `web/src/lib/audio.ts`; a new URL loaded mid-sentence restarts it (#47, #53).
- **A partial data set can look complete.** Chapters in parts made "recorded whole" a question with three
  answers in three places. One `recordedWhole` answers for all of them; any new consumer must use it.
- **`adapter-static` empties `web/build`**, so `web/build/.gitkeep` must stay committed or `go:embed` will
  not compile on a clean clone. The build script touches it back; `make clean` recreates it. Never commit
  the built output.
- **The fallback handler must not ask `http.FileServer` for `index.html` by name**: it redirects
  `/index.html` to `./`, and a directory without one is served as a listing.
- **One SQLite writer.** A second concurrent writer under WAL is how "database is locked" becomes a support
  ticket.
- **Migrations are append-only.** Migration 0005 rebuilds `renditions`; a database on 4 applies it at next
  start. Never edit a migration that has shipped.
- **`COPY . .` copies what `.gitignore` keeps out.** The `.dockerignore` is the only thing between a
  secrets file and a registry layer.
- **Never trust a claim that a mockup still cannot be rendered** (§6). It has been done twice this week.
- **Do not trust a green local `make check` alone for the frontend**: `pnpm run build` is part of it, and a
  build that only fails in CI is usually a lockfile or a version difference. Note the tool versions you used
  in the pull request if they differ from `docs/BUILD.md`.
- **A filled `.env` is never read.** `docker-compose.yml` reads `~/Vesper/.env` on the box, not here.
- **Decision numbers move.** #54 took D36 the day before this brief was used. Read the last one from
  `PLAN.md`, and if you add one out of order, fix the order.
