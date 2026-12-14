# 2026-12-14: the remote day, second run

A runbook for one long, unattended session in a **Claude Code remote runner**. Autumn is not at the keyboard
for most of the day and cannot answer anything, so every question this file can anticipate is answered here, and
every one it cannot is a judge call you make, do, and write down.

It is modelled on `docs/handoffs/2026-12-13-remote-day.md`, which worked: six slices merged, one round of review
each, no red `main`. The differences today are the machine (§0), the verification route (§5, there is no voice
box to reach) and the queue (§3).

You may open several branches and several pull requests, and you may merge your own under §4. You are expected
to work the queue in §3 in order, and to leave `main` green and the tree clean.

**Read in this order:** this file, then `AGENTS.md`, then `PLAN.md` (which wins over every other document), then
the issue named in each slice of §3. Where a slice description here and an issue disagree, the issue is the
detail and this file is the order and the gates; where they disagree about a *rule*, `AGENTS.md` and `PLAN.md`
win over both.

---

## 0. The machine: a remote runner, and no potato at all

This session runs in a Claude Code remote runner: a Linux container, a checkout of this repository, a `gh`
login, network, CPU enough for `go test -race` and a Chromium, and the ability to run every CI check. It has an
OpenRouter key available through a proxy.

**There is no potato and no tailnet.** This is the sharpest difference from yesterday. Yesterday's file allowed
`ssh` to the box for looking; today there is no route to it. Do not try, do not attempt a Tailscale login, and do
not write a check that needs one. Every slice in §3 is chosen so that the box is irrelevant to it.

**No spending.** The OpenRouter key exists so that a slice *may* call a chat or embedding model if it says so
below; no slice in §3 does, and `AGENTS.md` forbids running a real paid model in a test in any case. The paid
audio entry is never in a chain you build. Treat the key as present and unused, and say in the report if a slice
touched it at all.

**CI is yours to use.** `gh pr checks <n> --watch` and `gh run list` are allowed; there is no data cap. The image
build in CI is how the container gets tested, so do not build images locally.

**Nothing needs keeping awake.** No `caffeinate`, no `pmset`. Ignore that whole section of yesterday's file.

**Scratch space.** Throwaway scripts, fixtures, screenshots and the fake voice box (see §5) go in `/tmp`.
Nothing temporary is committed and `web/build/` is never committed.

---

## 1. Setup, before the first line of code

1. **Identity, forced, first.** This is the one thing that must be right before any commit, because a runner's
   default identity puts a bot's name on her work:

   ```bash
   git config user.name "Autumn Brown"
   git config user.email "autumn@grove.place"
   git config --get user.name      # must print Autumn Brown
   git config --get user.email     # must print autumn@grove.place
   ```

   Set it **repo-local** (no `--global`, which the container does not need anyway). If the harness exports
   `GIT_AUTHOR_NAME`, `GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME` or `GIT_COMMITTER_EMAIL` with anything else,
   `unset` them for the session, because they win over `git config`. After the first commit, check the result:

   ```bash
   git log -1 --format='%an <%ae> | %cn <%ce>'   # Autumn Brown <autumn@grove.place> | Autumn Brown <autumn@grove.place>
   ```

   Every commit carries that author and committer. Never set a second identity for a single commit, and never
   pass `--author`.

2. **GitHub auth.** `gh auth status` must show `AutumnsGrove`. If it shows a bot or an app, **stop** and write
   the report: do not push or merge with another identity.

3. **Toolchain.** Go 1.27.4 from `go.mod`, Node 26, pnpm 10.32.1, `gofumpt`, `staticcheck` 0.8.2,
   `golangci-lint` 2.15.0, and a C compiler for `-race`:

   ```bash
   npm i -g pnpm@10.32.1
   go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
   go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
   cd web && pnpm install --frozen-lockfile && cd ..
   ```

   A red piece that cannot be installed is named in the report and left for CI to judge. Never edit the Makefile
   to make a check pass and never drop a check from `make check`.

4. **Baseline.** `git checkout main && git pull --ff-only && make check` green, before anything changes. If
   `main` is red, that is the day's first job: fix it in its own pull request and say so in the report.

5. **Recon, and believe the repository.** It moved while this file was written:

   ```bash
   git log --oneline -12
   gh pr list                          # anything open is someone else's; leave it alone
   grep -n 'D[0-9]* —' PLAN.md | tail -2   # the next free decision number
   gh issue list --state open --limit 40
   ```

   Yesterday's session landed a whole-book job model (`PLAN.md` D43) and the reader's `?chapter=` link. If a
   slice below is already done, say so in the report and take the next one; do not duplicate or undo it.

6. **The day report is written as you go.** `docs/handoffs/2026-12-14-day-report.md`, on its own branch, merged
   as the last pull request of the day (§7). Notes written from memory at the end are worth a third as much.

---

## 2. The contract

**You may, without asking:** create branches, commit, push, open pull requests, merge your own pull requests
under §4, change code, tests, docs, `PLAN.md` and `mockups/`, run anything in `make`, install tooling, run
headless Chromium, and make judge calls where this file and the issue are silent.

**You may not:** push or commit to `main` directly; force-push; rewrite published history; merge anyone else's
pull request; approve a pull request; push to or rebase a branch you did not create; change GitHub repository
settings, branch protection, secrets or workflows; add a runtime dependency to the frontend or the Go module
that is not already declared; or add a third-party font, icon or script at runtime (`AGENTS.md`).

**Never, at all:**

- **The potato.** There is no route to it (§0). Do not attempt one, and do not write anything that would need it.
- **Secrets.** No key, token or password in the repo, a log, a fixture, a test, a commit message, a pull request
  or the report. The OpenRouter key is never printed, echoed, written to `/tmp` or put on a command line. No
  `.env` is committed.
- **Money.** No paid model in a test, no paid audio in a chain you build, no paid call in a check. #50 is the
  undecided policy and today does not decide it.
- **Tests that lie.** Never skip, disable or quarantine a test to get green, never `--no-verify`, and never
  weaken an assertion to fit a bug.
- **A numbers game.** Do not invent a duration, a cost, a chapter count or a percentage the service cannot
  answer. Omitting a line is always better than a plausible lie (`PLAN.md`, `mockups/README.md`).

**A red `main` blocks the queue.** If a merge turns `main` red, drop everything, fix it in its own pull request,
merge that, and carry on only then.

**Another session may be in this repository.** Pull `main` before each slice and read what landed.

---

## 3. The queue

`main` at the start of the day is whatever `git log --oneline -5` says, not a SHA written here. Each slice is one
branch off the current `main`, one pull request, and **merges before the next starts**. Tick the table as you go,
in the day report.

| # | Slice | Branch | Issue | Size |
|---|---|---|---|---|
| 1 | The shelf says what is recording | `feat/the-shelf-says-what-is-recording` | #48 (the half that is left) | one PR |
| 2 | A start does not burn an attempt | `fix/a-start-does-not-burn-an-attempt` | #57 | one PR, small |
| 3 | A link lands on the sentence | `feat/a-link-lands-on-the-sentence` | #92 | one PR |
| 4 | Keep what was uploaded | `feat/keep-what-was-uploaded` | #42 (first half) | one PR |
| 5 | Reparse in place | `feat/reparse-in-place` | #42 (second half) | one PR, the big one |
| 6 | The box answers while it renders | `fix/the-box-answers-while-it-renders` | #88 | one PR, Python |
| extra | An epub's own cover and author | `feat/an-epub-knows-its-author` | #87 (offline half) | one PR, small |
| extra | Search inside a book, FTS5 | `feat/search-inside-a-book` | #70 | one PR, large |

**Order matters** in two places: slice 5 needs slice 4 merged, and slice 3 is the only one where a mistake is
easy to make in the player, so it goes before the ingest work fills the day. If the day ends early, the extras
are what slips, in the order written, and the report says so.

A slice is done when §5's gates pass and its pull request is merged.

### 1. The shelf says what is recording (#48, the half that is left)

- Branch: `feat/the-shelf-says-what-is-recording`. Read issue #48 and `PLAN.md` D43 first; D43 is why a job
  belongs to the document.
- The problem it closes: a book that is being narrated says "Part narrated, 62%" on the shelf, which is stored
  narration and not what is happening. The player stopped being invisible in #91; the shelf still is.
- Server: `GET /api/v1/jobs` answers the active jobs across the whole library, `queued` and `running`, newest
  first, each as `GET /documents/{id}/jobs` already answers one of. `Store.ActiveJobs` beside
  `ActiveJobsForDocument` (`internal/store/jobs.go`), one query, no document filter. `docs/API.md` gains it
  beside the document-scoped one, in the file's style.
- Web: `library.ts`'s status line becomes a function of the document's stored narration *and* an active job for
  it: "Narrating, 62%" while one runs, and the existing wording otherwise. `mockups/Library.dc.html` already
  draws "Narrating, 62%", so build to it and **check the board first**: if it draws something else, the board
  wins and the still is re-rendered.
- Polling: the shelf is not the player. One `GET /jobs` every five seconds, only while any row is recording, and
  nothing at all when nothing is. Do not poll per document.
- A job for a document that is not in the current filter still counts: the count is about the book, not the row.
- Tests: the store query (finished left out, newest first); the handler (`200`, and an empty list on a quiet
  box); the pure label function in TypeScript, including "a job on one document does not touch another".
- Record the next free decision number: the shelf reports what is happening, not only what has happened.

### 2. A start does not burn an attempt (#57)

- Branch: `fix/a-start-does-not-burn-an-attempt`. Read #57 in full: the numbers and the log are in it.
- What goes wrong: the container starts, the voice probes time out because networking is not up yet, and the
  job's `attempts` climbs to three inside four seconds. Eight of those spread over a long book fail it for good,
  with no real error.
- The issue offers two shapes: a short grace period after process start in which a failed probe is not a chain
  failure, or a startup connectivity failure that does not increment `attempts` because nothing was sent and
  nothing was billed. Choose one, say why in the pull request, and record the decision.
- Read `internal/voice/chain.go` (`DefaultProbeTimeout`, `trustedFor`, the breaker) and
  `internal/narrate/service.go` (`ClaimJob` increments on claim, `finish` reads `job.Attempts`). If the fix
  belongs in the chain, the service does not change; if it belongs in the service, the chain does not. One of
  them, not both.
- Tests are the point of this slice: a chain whose first probe fails and whose second succeeds must not have
  recorded a failure; a job that hits the eighth attempt *after* real failures must still fail for good, so the
  fix cannot be "never count anything".
- No potato is needed: a fake driver with a clock and a failing probe is the whole test.

### 3. A link lands on the sentence (file the issue first)

- Branch: `feat/a-link-lands-on-the-sentence`. Read #92: it is the brief, and it has the question to settle
  first (chunk and word, or a byte offset).
- Where this comes from: #90 shipped `?chapter=` on the reader, so a chapter can be linked to. A bookmark is a
  sentence, and `positions`/`bookmarks`/`annotations` are all chunk-plus-word or byte offsets, so the same move
  gets much closer: `?chunk=N&word=M` lands on a sentence, and `?at=<byte offset>` lands inside one.
- Decide which the URL carries (chunk and word is enough for a bookmark; a byte offset is what an annotation
  has) and write it down. The rules from D41's exception still hold: a link names where to open, it never starts
  playback, and it does not move her saved position. The address bar keeps naming where she actually is, by
  `replaceState`, as it does for the chapter today.
- The shelf's chapter rows were the first client; a bookmark row that copies its own link is the obvious second,
  but only do that if it fits in the same pull request without a new sheet.
- Reject junk exactly as `chapterFrom` does, and fall back to the saved position rather than to nothing: a stale
  link must open the book.
- Tests: the pure parser beside `chapterFrom` in `chapters.ts` (or `timeline.ts` if the offsets belong there);
  a fixture-driven browser check that a link to a sentence in a *middle* chapter lands there, does not play, and
  does not write `positions`.

### 4. Keep what was uploaded (#42, first half)

- Branch: `feat/keep-what-was-uploaded`. Read #42: this is its "Retain the source (going forward)" half, and the
  second half (#5) depends on it.
- The bytes of an upload are discarded after ingest today, so the only way to correct a parse is to find the file
  and upload it again, throwing away the title, the date, the progress and the place in the shelf.
- Store them under `data/sources/<doc-id>`, record it in `docs.source_ref` (the column exists and is empty), bounded
  by the same 25 MiB upload cap that already refuses a larger file. A pasted text has no source; a fetched URL
  stores what was fetched, not the URL.
- Deleting a document deletes its source, in the same transaction as the rest of the delete, with a test. The
  audio is a cache and is never deleted (D10); the source is not a cache, it is hers.
- `docs/API.md` says what `source_ref` now means, if it says anything about it at all; `docs/INSTALL.md` or
  `docs/BACKUP.md` gains a line if the data directory's shape is documented anywhere, because `data/sources/` is
  now part of what a backup keeps.
- No endpoint yet: this slice is storage and lifecycle only. Slice 5 is the verb.
- Tests: a document added from a file has its source byte-for-byte; a paste has none; the source is gone after the
  document is deleted; a document whose source was removed by hand is not an error.

### 5. Reparse in place (#42, second half)

- Branch: `feat/reparse-in-place`, off `main` after slice 4 is merged. This is the biggest slice of the day; if it
  runs long, stop at a green half rather than at a broken whole, and say which half landed.
- `POST /api/v1/documents/{id}/reparse` re-runs `ingest.Ingest` over the retained source and replaces chapters and
  chunks **in one transaction**. The id stays: it is the hash of the *old* text, so the row is updated in place
  rather than re-added, and the new text's hash is stored on it.
- What must survive, from #42: the title (unless she never set one), the source kind, the creation date, the
  position, the bookmarks and the annotations. Progress remaps to the first surviving word of her old position; if
  it is gone, it falls back to the start of the containing chapter and the answer says so. Bookmarks and
  annotations remap by their quote (`annotations.quote` exists for exactly this) and are reported as stale rather
  than dropped when the text has moved.
- Refuse clearly, with the sentence the issue gives, when there is no retained source: `409` or `422`, not a silent
  no-op and not a text-only re-chunk that cannot recover epub structure.
- Take a snapshot first (`VACUUM INTO`, or the snapshot subcommand's own path) so a failed reparse leaves the
  document whole, and test that: a failure mid-reparse leaves the old document readable.
- Audio is reused automatically because segments are content-addressed; a reparse spends nothing on sentences that
  still exist. Say that in the pull request, and say what it would *not* reuse (a changed sentence).
- `docs/API.md` gains the endpoint in the file's style; a decision is recorded (a reparse is an explicit replace,
  not a new document, so D11 is not violated).
- Tests: the issue's list — same id with a changed parse, spans that slice back exactly, progress remapped, a
  refusal with no source, a chunker-only change that keeps the id and reuses audio, delete removes the source, and
  an interrupted reparse that leaves the old document whole.

### 6. The box answers while it renders (#88)

- Branch: `fix/the-box-answers-while-it-renders`. Read #88: the measurements are in it.
- `voicebox/src/vesper_voicebox/app.py`'s `speech` and `timed_speech` are `async def` doing blocking work inline,
  so `/health` waits for the whole sentence. A probe has 500 ms and a busy box looks dead.
- The fix is the ordinary one: the blocking render goes to a thread (`asyncio.to_thread`, or a small executor) so
  the loop keeps answering `/health` and `/v1/audio/voices`. Keep the endpoints' shapes and the timings exactly as
  they are; this slice changes scheduling, not output.
- Tests: `voicebox/tests/` (pytest, pure logic, no model). Add one that starts a render against a slow fake
  synthesiser and asserts that `/health` answers while it is in flight. No model download needed, and no Mac: the
  fake is the point.
- Report honestly that no real box was involved: the test is the gate, and Autumn's check on the Air is the live
  one.

### Extras, only if the queue above is merged and the day is not over

- **An epub's own cover and author** (#87, the offline half): an epub usually carries `dc:creator` and a cover
  image, which costs nothing and needs no host. It is the cheapest part of #87 and it makes the shelf's meta line
  and its drawn cover real. No network, and no new outbound host: this is *not* the Open Library idea, which is
  its own decision.
- **Search inside a book, FTS5** (#70): server first (confirm FTS5 is in the `modernc.org/sqlite` build with a
  test before designing around it), then the API, then the reader's own search. The issue is the plan; this is a
  full day on its own, so only start it if the day has hours left, and stop at the API if it is half done.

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

- Commit subjects: lowercase type and scope, imperative, present tense, under 50 characters, no full stop. One
  branch, one pull request, small commits inside it. A pull request over about 600 changed lines (not counting
  tests, `web/pnpm-lock.yaml` and `mockups/`) is two pull requests.
- The pull request body mirrors the repository's recent merged pull requests: what it is, what it is not, the
  board it matches or the deviation and the board change that goes with it, how it was checked (commands, widths
  looked at), the decision number it added, and a line for anything that could not be checked here.
- A new decision is appended to `PLAN.md` in the pull request that makes it, in the existing style
  (`D44 — ...`) and immediately after the previous one. The next free number is whatever
  `grep -n 'D[0-9]* —' PLAN.md | tail -1` says plus one: yesterday's session took D43, so do not assume.
- Update `PLAN.md`'s status rows in the pull request that makes them true.

**Review.** Use the `subscribe_pr_activity` tool if the harness has it: subscribe once the pull request is up,
then end the turn, and CI results and review findings arrive as their own turns. If it does not exist, use
`gh pr checks <n> --watch` once per pull request; that is the only polling allowed. pi-review has found a real
bug in every round of this work so far. Read each finding against the code before changing anything, fix what is
right, reply when you decline and say why, then resolve the thread:

```bash
gh api graphql -f query='query { repository(owner:"AutumnsGrove", name:"Vesper") { pullRequest(number:N) {
  reviewThreads(first:30) { nodes { id isResolved comments(first:1) { nodes { databaseId body } } } } } } }'
gh api repos/AutumnsGrove/Vesper/pulls/N/comments/<databaseId>/replies -f body='...'
gh api graphql -f query='mutation { resolveReviewThread(input:{threadId:"PRRT_..."}) { thread { isResolved } } }'
```

**Merge.** You may merge your own pull request, and only when all of these hold:

1. every check on the current head is green, and the head has not changed since;
2. every pi-review thread is answered and resolved;
3. pi-review has posted for that head. If CI has been green for 30 minutes and no review has arrived, merge anyway
   and say in a comment that the review did not arrive;
4. `make check` was green on that head locally.

```bash
gh pr merge N --merge          # merge commit, never squash
git checkout main && git pull --ff-only
git log --oneline -1           # the merge commit, not your branch tip
```

Confirm CI on `main` is green before starting the next branch.

---

## 5. Verifying a UI slice with no voice box

Yesterday's file leaned on a real voice box on the tailnet. **There is none today** (§0), so every slice is
verified with fixtures, and that is a fair trade: none of the queue's slices needs audio to be correct.

Two things follow from running on Linux rather than macOS:

- **A small window is honest here.** `--window-size=390,844` in headless Chromium means 390 CSS px on this box.
  On Autumn's Mac it does not (macOS clamps the window, the app lays out at ~490 and the screenshot is clipped),
  which made yesterday's phone screenshots worthless. Check one: render a known page at 390 and confirm the
  layout is the phone's, with the bottom navigation, before trusting a single narrow screenshot.
- **The headless trick works and needs no Playwright.** For a screen that needs real data, run the service from
  source against a throwaway data directory and a **fake voice box** (yesterday's runner did exactly this: a
  small Python `http.server` answering `/health`, `/v1/audio/voices` and `/v1/audio/speech/timed`, 1.5 s a
  sentence, one generated MP3 base64'd per sentence). That harness caught a real defect in #91, so use it:
  paste a 300 sentence text, queue a whole-book job, and look at what the screens say while it runs.

```bash
# the service, from a checkout, with nothing paid anywhere in the chain
VESPER_DATA_DIR="$(mktemp -d)" VESPER_TTS_URL="http://127.0.0.1:8899" ./bin/vesper &
H='Tailscale-User-Login: dev@localhost'
curl -s -H "$H" -d '{"text":"..."}' http://127.0.0.1:8900/api/v1/documents
# the frontend's own dev server forwards /api and sends that header itself (docs/BUILD.md 2)
cd web && pnpm dev --port 5199
# and a shot, at a width you have checked means what it says
chromium --headless --disable-gpu --hide-scrollbars --window-size=1440,900 \
  --virtual-time-budget=4000 --screenshot=/tmp/shot.png "http://localhost:5199/read/<id>"
```

- `--virtual-time-budget` compresses time, so a 1 s poll fires in a burst. That is how #91's first version
  produced a red "cannot be reached" banner for one failed poll in the burst. Keep the budget short, and do not
  take a burst-induced failure as a product bug without reproducing it at normal speed.
- Look at the screenshots with the image reader next to `mockups/previews/*.png`. Reading the CSS instead is how
  a layout bug ships; #91's own review found two behaviour bugs that no amount of CSS reading would have shown.

An item is done when: `make check` is green; it matches its board at the widths that board covers, looked at in a
browser against `mockups/previews/*.png`; every control is at least 44 by 44 in every state built; state is never
colour alone and `prefers-reduced-motion` turns the auto-scroll into a jump; logic worth naming lives in a `.ts`
file with a test beside it; and the copy rules hold (grep the diff for `—`, `–` used as a dash, and emoji-shaped
characters).

The 44 px sweep, in the same harness:

```js
const small = await page.evaluate(() =>
  [...document.querySelectorAll('button, a, input, [role=slider], summary')]
    .map((el) => ({ el, r: el.getBoundingClientRect() }))
    .filter(({ r }) => r.width > 0 && (r.width < 44 || r.height < 44))
    .map(({ el, r }) => `${el.tagName} ${el.getAttribute('aria-label') ?? el.textContent.trim()} ${r.width}×${r.height}`),
);
```

Run it with each sheet, dialog and menu open.

---

## 6. Changing a mockup, and rendering a still

The boards are Design Component pages and need the canvas runtime, which is not committed. You can edit them as
text and render a still without it. The exact transformation that works, from yesterday:

1. Read the board, remove `<script src="./support.js"></script>`, the `<x-dc>` / `</x-dc>` and `<helmet>` /
   `</helmet>` tags. Keep the `<script type="text/x-dc" ...>` block: it is inert without the runtime, and the
   pages have rendered correctly with it in place.
2. Replace `{{pillVars}}` with the Amber row:
   `--pill:#F5B94E;--acc:#F5B94E;--onpill:#16131E;--onacc:#16131E;--band:rgba(245,185,78,.22);`
3. `page.setContent(html, { waitUntil: 'networkidle' })`, await `document.fonts.ready`, wait 500 ms, then
   screenshot at the board's own size from `mockups/canvas.json` (1440×900, 1024×768, 390×844), scale 1. The
   Google Fonts in the board are fine for a still: it is a design image, not the app. If you use Chromium's own
   `--screenshot`, write the substituted HTML to `/tmp` first and point it at `file://`; that is what produced
   yesterday's stills.

Write the preview to `mockups/previews/<name>.png`, add the board to `mockups/canvas.json` and to the README's
table, and keep the README's prose true in the same pull request. If a still will not render cleanly in 20
minutes, commit the board without a preview and write "preview not rendered" in the pull request. Never skip the
board: the mockup and the code do not drift.

A deviation from a board is fixed in the board, in the same pull request, with the still rendered again.

---

## 7. The day report

Last pull request of the day: `docs/handoffs/2026-12-14-day-report.md`, merged like everything else, and then
`main` confirmed green. It is written for Autumn, who has been away all day, and for the next session. Keep it
under two pages and make it say:

- **The queue, as it finished.** The table from §3, with each slice marked merged and its pull request number, or
  not started and why.
- **What the day changed that she will notice**, in one line each, in her words rather than the code's.
- **The decisions**, by number, one line each.
- **What was not done, and what it needs.** Anything deferred, blocked or half finished, with the exact next step.
- **Judge calls.** Every place this file was silent and you decided: what you decided, why, and what would change
  your mind.
- **What nearly went wrong.** The thing you almost shipped, the test that did not catch it, the screenshot that
  looked fine and wasn't. This section is the most valuable one and the easiest to leave out.
- **Autumn's checks**, as a short list of things only a person with the box and the ears can confirm.

---

## 8. If something is wrong

- **`main` red** → stop the queue, fix it in its own pull request, merge, confirm, carry on.
- **A check that will not go green for a reason outside the change** (a flaky test, a dependency download) →
  retry once, then say so in the pull request and in the report; do not disable it and do not weaken it.
- **`gh auth` wrong, or the identity wrong after a commit** → stop before merging anything, and say it in the
  report. History with the wrong author is worth stopping for; it is not worth rewriting published history to
  fix, so the report says which commits carry it.
- **No review arrives all day** → merge on green under §4 rule 3, and say so.
- **A slice turns out to be two slices** → the first half merges, the second is a new branch and a new pull
  request, and the report says which half landed.
- **The day ends early** → merge what is green, leave nothing half-pushed, write the report, and stop. A clean
  stop is a good outcome; an unfinished branch on `main` is not.
