# 2026-12-14: the day report

Read this first. The queue in `docs/handoffs/2026-12-14-remote-day.md` is finished and both extras landed in part:
eight pull requests (this report is the ninth), each merged with a merge commit after every check on its head was green, every pi-review
thread answered and resolved, and pi-review had posted for that head. `main` was confirmed green after each merge.
No box, no tailnet and no paid model was touched; every check used fakes. Commits carry `Autumn Brown`.

The day started late: I scheduled the 8am wake for the wrong date (I read the UTC date as yours) and began at about
8:49, after you pointed it out. Nothing was lost, but the first hour was.

## The queue, as it finished

| # | Slice | PR | Merge | Decision |
|---|---|---|---|---|
| 1 | The shelf says what is recording (#48) | #96 | `ab1c2cb` | D44 |
| 2 | A start does not burn an attempt (#57) | #97 | `32ae8f8` | D45 |
| 3 | A link lands on the sentence (#92) | #98 | `1321bc2` | D46 |
| 4 | Keep what was uploaded (#42, first half) | #100 | `edc856d` | D47 |
| 5 | Reparse in place (#42, second half) | #102 | `afc1d04` | D48 |
| 6 | The box answers while it renders (#88) | #103 | `2716f41` | none |
| x | An epub knows its author (#87, offline half, author only) | #104 | `07474e5` | D49 |
| x | Search inside a book (#70, server half) | #105 | `19b21d6` | D50 |

## What you will notice

- The shelf says "Narrating, 40%" or "Waiting to narrate" while a book records, and refreshes itself every 5 s
  only while something is recording.
- A container update no longer burns one of a job's eight attempts when the voice boxes are a little slow to answer on start.
- A link such as `/read/ID?chapter=3&chunk=146&word=2` opens on that word, paused, and does not overwrite your saved place
  until you play or seek there.
- Uploads are kept (`data/sources/<doc-id>`), a book can be read again in place, an epub's author shows under its
  title, and `GET /documents/{id}/search?q=` finds sentences. The last two have no screen for reparse or search yet.

## Decisions

D44 the shelf reports what is happening, polling only while recording. D45 the voice chain, not the service,
forgives a start. D46 a link names a chunk and a word, not a byte offset. D47 an upload is hers, kept, not a cache.
D48 a reparse is an explicit replace and her marks follow their words. D49 a document knows its author, from the
file only. D50 search is a derived index over the sentences and cannot go stale.

## Not done, and what it needs

- **A screen for reparse** (a button on the Book tab, which would show `would_change` first) and **a search box in
  the reader.** Both need a mockup first (D26). The API for each is merged and documented.
- **Epub cover image.** Needs a bounded, content-sniffed, same-origin endpoint (no SVG) and a change to `Cover.svelte`.
- **Sources are not in the nightly offsite backup** (`docs/BACKUP.md` says so). Your decision: they are other
  people's books up to 25 MiB each.
- **Replace on re-upload** (the other half of #42, for books added before today): not started. A reparse needs a
  saved file, so books already on the shelf have none until they are uploaded once more.
- **The migration's one-time search rebuild** for books already on the shelf is covered by a probe in review, not a test.
- The bookmark row's "copy link" control (#98) was not built.

## Judge calls

- **The grace lives in the chain, not the service (D45).** The service's backoff is untouched. I would revisit if the
  chain's breaker ever needs to see a start differently from a failure.
- **No `VACUUM INTO` before a reparse (D48).** One transaction gives the same guarantee and a test pins it. I would
  revisit if a reparse ever grows a step that is not in the database.
- **A reparse keeps the title, and takes a new author only if one is named.** There is no rename, so a better
  title from a better parse is not taken. Say if you would rather it was.
- **A reparse does not carry a paid whole-chapter recording**, but its cost is written to `retired_spend`
  (migration 0009) so a book still reads as costing what it cost.
- **A search returns document order, not rank**; a query over 12 words is refused, not shortened.
- **The polling in D44 does not cover a job started on another device** until the next page load.

## What nearly went wrong

- **A page freeze.** Any multi-chapter book opened without a matching `?chapter=` pinned a tab at 100% CPU: the
  address guard read `page.url`, which `replaceState` never updates. Found while verifying #98; fixed there.
- **A link that overwrote her place.** A plain `?chapter=2` link replaced the saved position (chunk 3 became chunk
  24) because loading the audio sets the current word and leaving saves it. Fixed with `linkedKey`.
- **A mutation check that proved nothing.** On #97 my "fails without the fix" run did not compile (an unused
  variable), and I had already said it in a reply. I redid it and confirmed, but the order was wrong.
- **A test that passed on the broken code, twice.** The re-add test on #100 and my first `/health` test on #103 both
  passed against the code they were meant to catch. pi-review caught the first; I caught the second by measuring
  the event loop's longest gap instead of one probe's latency.
- **Reparse changed what an id means.** A reparsed row keeps `hash(old)[:16]` while storing the new hash, so
  uploading the old text again overwrote the first document's saved file and then failed on the key. pi-review
  found it; `AddDocument` now gives the new upload its own id. It also found that a reparse zeroed a book's paid spend.
- **Prettier reformatted `PLAN.md` and a mockup README** when I ran it over the wrong paths. I reverted both and
  re-applied only my edits.
- pi-review found a real bug on six of the eight PRs (#96, #97, #98, #100, #102, #105); #103 and #104 came back clean.

## Autumn's checks

- Play a sentence link on the Air by ear and confirm the audio starts on the named word after you press play.
- Re-run `voicebox/deploy/install.sh` on each Mac, then confirm a `/health` probe during a long render answers in
  under 500 ms from the potato (#103 is only tested against a fake).
- After the next container update, watch a book record through it: the first probe should no longer cost an attempt.
- Upload an epub, then `POST /api/v1/documents/ID/reparse` without `?confirm=1` and read what it says would change.

## Container notes

`TestFetchRefusesLoopback` fails in this container only (no IPv6) and on `main`; `make nocgo` needs `CGO_ENABLED=0`
exported. CI, which is the judge, was green on every head.
