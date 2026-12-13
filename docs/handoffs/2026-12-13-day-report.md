# 2026-12-13: the day report

Read this first. The unattended queue in `docs/handoffs/2026-12-13-remote-day.md` is finished: seven pull
requests, each merged with a merge commit after its checks were green and pi-review had read it, and `main`
confirmed green after every merge.

Baseline was `9195e65` (the #61 merge) with `make check` green. The runner was Pi on her laptop, with
`caffeinate` holding the machine awake, `gh` as `AutumnsGrove`, and Go 1.27.4, Node 26.7.0, pnpm 10.32.1,
gofumpt 0.12.0, staticcheck 0.8.2 and golangci-lint 2.15.0 on `PATH`.

## The queue, in merge order

| # | Slice | Branch | PR | Merge | Decision |
|---|---|---|---|---|---|
| 1 | Bookmarks | `feat/bookmarks-in-the-margin` | #62 | `53c5acb` | D37 |
| 2 | Annotations, the API | `feat/annotations-api` | #63 | `2b9f2df` | D38 |
| 3 | Annotations, in the reader | `feat/annotations-in-the-reader` | #64 | `bc0adbe` | D39 |
| 4 | The shelf on a laptop, and deleting | `feat/the-shelf-on-a-laptop` | #65 | `1aaa9ee` | D40 |
| 5 | A player that outlives the screen | `feat/a-player-that-outlives-the-screen` | #66 | `e62c293` | D41 |
| 6 | Settings and the update handshake | `feat/settings-and-the-update` | #67 | `6c54ab8` | D42 |
| 7 | The audit | `feat/the-audit` | #68 | `6f75795` | none |

The extra slice, S5 (the vault cold fetch), was **not** started. The queue was finished and this report was
the next thing due; S5 needs its own read-only Cloudflare credential and a change on the potato, and it is
the first of the next three things below.

## What landed

- **Bookmarks (D37).** `GET/POST /documents/{id}/bookmarks`, `DELETE /bookmarks/{id}`, `docs/API.md` §5b, the
  header toggle, and the phone sheet's and laptop rail's Contents | Marks pair. The list is one component with
  a kind on each row, so highlights and notes were kinds rather than a second list.
- **Annotations, the API (D38).** Migration `0007_annotations.sql`, the store with a transactional 5,000 cap,
  `GET/POST /documents/{id}/annotations`, `PATCH/DELETE /annotations/{id}`, `GET /documents/{id}/annotations.md`,
  and `docs/API.md` §5c. The server fills `quote`; a stale row is returned, not dropped. The Markdown export has
  a golden test, including a separator offset and an offset past the last chapter.
- **Annotations in the reader (D39).** Selection to byte offsets on every run, word-edges snapped, the tint and
  underline drawn over runs (no CSS Custom Highlight API), the selection menu, the edit menu, the note sheet,
  the Marks list with All/Bookmarks/Highlights/Notes and Copy Markdown / Download .md, `H`, `N`, `Esc`, and a
  remembered per-tab mark color.
- **The shelf and deleting (D40).** The laptop's cover grid and detail panel, the panel reading only the
  selected document's narration, an honest audio line, Re-narrate and Narrate the rest, and the measured delete
  dialog (`409`'s `would_remove` in words, only confirm sends `?confirm=1`, Cancel focused first). The phone
  and iPad reach the same dialog from a per-row action. This closes D32's gap.
- **The player that outlives the screen (D41).** One tab-wide `Player` the reading route adopts; keep on the
  same document, replace on another (save first), `destroy` only on the final close; `mediaSession` metadata and
  handlers; the mini player on phone/iPad and the phone's bottom navigation, both above the routes.
- **Settings and the update handshake (D42).** `internal/update`, `docs/API.md` §7, `VESPER_SIGNAL_DIR` and the
  `update-signal` mount, and the Settings screen: build, update state and the two buttons, voice boxes with no
  machine name, and the Appearance sheet. The app still never updates itself.
- **The audit (no decision).** `axe-core` (scratch install, not a dependency) over the library, reader, Add,
  Appearance, Voice, Contents, Marks and Settings at 390, 1024 and 1440: zero serious or critical violations.
  No control under 44 by 44 in any state; focus rings visible; 320 px and 320 px at 200% text with no overflow;
  reduced motion checked. Fixes: `role="img"` on the note glyph, a wrapping transport row with a physical 44 px
  target, a wrapping reader header, and a `minmax(0, 1fr)` library grid.

## Judge calls made alone

- **The bookmark list has no per-row delete.** The board draws a row as one button; the toggle-off opens a
  small confirmation. A bookmark can be removed after tapping its row to seek there.
- **Bookmark clocks are read per marked chapter** when the list is opened (the current chapter reuses the
  player's words). A chapter whose timeline cannot be read keeps its sentence and loses only its clock.
- **A highlight is word-aligned in narrated text** (an endpoint in a word snaps to that word's edge) and exact
  in un-narrated text; the editor splits un-narrated runs at the mark, and never splits a word run.
- **The overlay is drawn by wrapping runs**, not the CSS Custom Highlight API, so there is no second drawing
  path for an older iPad.
- **The phone edit menu wraps to two rows; the laptop rail's filters wrap and its export buttons stack.** The
  boards do not draw those two states; the layouts they do draw match.
- **The laptop shelf is the board's cover grid**, though the brief called it a list; the board wins, per D26.
- **The audio line says what exists** ("2 h 12 m of audio so far") or is omitted; "when finished" is a
  projection the API cannot make. The board's copy was corrected.
- **Re-narrate asks for the chapter on screen**, while Narrate the rest asks for everything; both reuse
  recorded audio (content-addressed).
- **The mini player is on phone and iPad, not the laptop**; the bottom navigation is phones only. Both are
  drawn in `Library.dc.html` and its still was re-rendered.
- **`Player.reset()` is the replace path; `destroy()` is the tab-close teardown.** A singleton cannot be
  destroyed and reused.
- **The update build stamp is threaded from `Options.Version`**, so `/healthz` and `/api/v1/system` cannot
  disagree. The two update POSTs require a JSON object and refuse cross-site requests.
- **`available.current`/`latest` are digest prefixes, not versions**, so the Settings wording no longer prints
  them as one.
- **`--target` is a physical 44 px**, so 200% text does not double the icon targets and overflow a narrow phone.

## Verified

- `make check` green on the branch tip before every merge (fmt, vet, staticcheck, golangci-lint, `-race`, the
  web check, the scripts check, and the 127 web unit tests).
- Go handler tests for every new status: bookmarks, annotations (including the export golden and the stale and
  separator cases), and the update handshake (temp folder, `409`, `503`, cross-site `403`, a raw tab, a stale
  heartbeat).
- Throwaway Playwright checks against the built app with fixtures: bookmarks, annotations (synthetic selection,
  the menu, the note sheet, the edit menu), the laptop shelf and delete, the player (leave keeps playing,
  return without a reload or seek, save before swap, chapter advance), Settings configured and unconfigured,
  and the audit above. The scripts and screenshots live in `/tmp`, not the repo.
- Stills for the changed boards re-rendered headless: `library-phone`, `library-laptop`, `settings-phone`.

## What could not be checked here

- **The real voice box.** Every audio-using browser check used a generated silent WAV and fixtures; the paid
  fallback was never in the path. The reader, bookmarks, annotations and the player still want a look with a
  real box and a few real paragraphs (accents, curly quotes, a hyphenated word).
- **A real iPad and phone**, including touch selection, the lock screen and media keys, and the home-indicator
  safe area. The audit is headless Chromium at three widths.
- **A real screen reader.** Focus rings and the native dialog trap were checked, not a spoken reading.
- **The potato.** `docker ps` and its state were not changed and no update was run; the box was not deployed
  to and its data was not touched.
- **The >275% text cosmetic edge**: rem-sized glyphs inside 44 px icon buttons can draw past the button, though
  nothing overlaps or clips at 200%.

## PLAN status

- `S1` "next is the audit" was stale; it now says bookmarks, annotations, the shelf and delete, the mini
  player and bottom navigation, Settings and the update handshake, and the audit are done.
- `S3` is done (add, list, resume, bookmarks, the laptop shelf and delete).
- `S7` is done (API, export, reader UI and marks list).
- `D37` to `D42` are appended after `D36`; no decision numbers were reused or reordered.

## Left of the queue, and the next three things

Nothing is left of today's queue. In order:

1. **Deploy the day's work.** On the potato, `git pull` in `~/Vesper` (the compose file needs the
   `update-signal` mount before the next update), then the update through the watcher; verify `/healthz` and
   the Settings screen on the box.
2. **Try it on the real devices.** Read a few paragraphs from the real voice box, select and highlight with a
   finger on the iPad, and check the lock screen and media keys on a phone.
3. **S5, the vault cold fetch.** Mint its own read-only Cloudflare credential (never the backup's), scoped to
   the bucket, store the value on the laptop and put it on the potato as the variable the plan names; then the
   cold-fetch path and its integration test. This is the "extra" slice that did not start today.

## Slips worth knowing

- Twice I committed on **local** `main` by mistake; both times it was caught before pushing, the commits were
  moved to a branch and local `main` was reset to `origin/main`. Nothing published was rewritten.
- The `caffeinate` process started at 09:40 (pid in `/tmp/vesper-day.caffeinate`) is stopped as the last step,
  after this report is merged and `main` is confirmed green. If it is still running, `pkill caffeinate`.
