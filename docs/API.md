# The API

`/api/v1` is the only surface, and the player is its first client (D11). This is the contract: what a caller
sends, what it gets, and the few places it differs from the sketch in `PLAN.md` (D25). The code is
`internal/serve/api.go`; the tests in `internal/serve/api_test.go` are the executable version.

## 1. Rules for every endpoint

- **Identity.** Everything except `/healthz` needs one of two explicit doors. The player arrives with
  `Tailscale-User-Login`, which `tailscale serve` sets. A service consumer arrives with
  `Authorization: Bearer <token>`, where the token is the value of `GLIMMER_TOKEN_<CONSUMER>` in the
  environment; the consumer's lowercased name is what appears in the logs and never the token. A request that
  carries an `Authorization` header is judged by that header alone: a bad token is `401` and does not fall
  back to the browser door. A missing or refused credential is `401` with `Cache-Control: no-store` and
  nothing else happens. `/healthz` is exempt from both doors. On a box whose host bridge exposes Glimmer to
  a container network, the bridge forwards to a second loopback listener (`127.0.0.1:8901`) that accepts
  only `Authorization: Bearer` and refuses `Tailscale-User-Login` (D61).
- **JSON in, JSON out**, `Cache-Control: no-store`, errors as `{"error": "..."}`. An error says what happened
  and what to do about it, never the internals: a `500` says only that the log has the detail.
- **Strict bodies.** An unknown field is a `400`, so a typo fails loudly instead of being ignored. Bodies are
  64 KiB, except `POST /documents`, which is 8 MiB because it is the one request that is a book.
- **Offsets are UTF-8 byte offsets into the document's `text`.** That is the one coordinate space the system
  has. JavaScript indexes strings in UTF-16 code units, so a client converts once per document (encode the
  text, build a byte-to-index table) and not once per word.
- **Unknown paths under `/api/` answer in JSON**: `404`, or `405` with `Allow` for a real path and the wrong
  method.

## 2. Documents

| | |
|---|---|
| `POST /api/v1/documents` | Three shapes. **JSON** `{"text": "...", "title": "..."}`, or `{"url": ...}`, which fetches that one page and reads its prose (see below). **A file**, as the raw request body with `?name=<filename>`, which is how an epub, a markdown file or a text file arrives: the name tells the box what it was given, because browsers send `application/octet-stream` for an epub as often as the right type. `.epub` gets its chapters from the book's own contents, `.md` from its level 1 and 2 headings, and `.txt` is one chapter. `201` with the document, or `200` with the existing one if the text, once normalised, is already saved. A document and a list row carry `author`: an epub's creator, or an empty string for a paste, a link and a book that names nobody. A book added before the field existed gets it when it is read again (`reparse`). They also carry `origin`: the bearer consumer's name for a document sent through the service API (`harbor`, `ink`, `polaris`), or an empty string for one added in Glimmer through the browser door. Saving the same text again keeps the origin the document already has, and a reparse leaves it alone. Documents that landed before the field existed have an empty origin; an operator can list and set them by hand with `glimmer origin` (`docs/INSTALL.md`). |
| `GET /api/v1/documents` | `?limit=1..100` (50) `&cursor=`. `{"documents": [...], "next_cursor": "..." or null}`, newest first. A cursor is opaque. Each row has `id`, `title`, `author`, `origin`, `source`, `word_count`, `chapters`, `chunks`, `narrated`, `duration_ms` and `progress`. `origin` is the app that sent the document, empty for one added in Glimmer (D62). `narrated` counts the chunks that need nothing more in the document's own voice (recorded, or with nothing to say), so `narrated == chunks` is a finished recording; `duration_ms` is the recorded length so far, or null before any; `spent_micro_usd` is what the paid fallback was billed for this book, in millionths of a dollar (D36), zero when the boxes narrated it; `progress` is as in the document, or null. |
| `GET /api/v1/documents/{id}` | The document: `id`, `title`, `author`, `origin`, `source`, `word_count`, `chunks`, `chapters` (`idx`, `title`, `level`, `start`, `end`), `progress` (`chunk`, `chapter`, `word`, `updated_at`, or null), `model`, `voice` (see below), `spent_micro_usd` (what the paid fallback was billed for it, in millionths of a dollar, D36) and `text`. `?text=none` leaves `text` out, for a client that takes one chapter at a time from its timeline. |
| `DELETE /api/v1/documents/{id}` | Without `?confirm=1` it changes nothing and answers `409` with `would_remove` (`chunks`, `words`, `text_bytes`). With it, `204`. Recordings are never removed; the saved copy of the file the document was made from is. |
| `GET /api/v1/documents/{id}/search?q=<words>&limit=<n>` | The sentences of one document that hold every word typed, in document order: `{"query", "hits": [{"chunk", "chapter", "word", "start", "end", "text"}], "more"}`. `chunk`, `chapter` and `word` are the address a bookmark and a link use, so a hit opens where a link would (`word` is where the first typed word is, or 0); `start` and `end` are the sentence's offsets into the text; `text` is the sentence, cut at 240 characters. The words are matched case- and accent-blind, the last one as a prefix unless it is in double quotes, and a phrase in double quotes is kept whole. What is typed is words, never query syntax: `NOT`, a bare quote or a hyphen are not an error. `limit` is 20 by default and at most 50; `more` says there were further hits. A blank query is an empty list, a query over 200 characters, or with more than 12 words or phrases, is `400` (it is refused, not shortened), an unknown document is `404`. The index is derived from the sentences by triggers, so it follows a reparse and a delete in the same transaction. |
| `POST /api/v1/documents/{id}/reparse` | Reads the document's saved file again with the parser as it is now and replaces its chapters and sentences in place, in one transaction. The id, title, source kind, creation date and saved file stay. Without `?confirm=1` it parses and changes nothing, answering `409` with `would_change` (`text_changed` and `before`/`after` for `chapters`, `chunks`, `words`). With it, `200`: `text_changed`, the same three pairs, `chunks_reused` (sentences whose exact text the old parse had, so their recordings are still valid), `position` (`none`, `kept`, `moved`, or `chapter` when her sentence is gone and she is at the start of its chapter), `bookmarks` and `annotations` (each `kept`, `moved`, `stale`) and a `message` sentence when her place moved. A stale highlight or bookmark is kept, never dropped. `409` when the document has no saved file ("upload the file again to replace it"), is being recorded, or would become exactly another document's text; `400` when the new parse has no text. |

The id is the first 16 hex characters of the SHA-256 of the normalised text, so the same text is the same
document wherever it is saved. `internal/ingest` reads the source into chapters and `text.Assemble` builds the
one string from them, so a document with chapters has one span per chapter and every offset points into that
string. A text with no letter or digit in it is `400` ("nothing to read"), one over 4 MiB once normalised is `413`.
An upload over 25 MiB is `413`, an archive that decompresses past its bounds is `413`, a file that is not a
readable book or that carries an entry name which would leave the archive is `400`, and a source this box
cannot read yet is `501`.

A **link** is fetched once, at the moment she asks for it, and becomes one chapter: a page hands us paragraphs,
not chapters, and inventing chapter boundaries would put offsets in the database that nothing can vouch for.
Its title is the page's social-card title, then its first `h1`, then `<title>`, then the address. The fetch is
bounded and guarded (`internal/fetch`): `http` and `https` only, no credentials in the URL, 5 MiB of
body, 10 s, three redirects, and every connection checked at dial time so it reaches nothing but a public
address. Loopback, private ranges, link-local (including the metadata endpoints), multicast and the tailnet
(`100.64.0.0/10`, `fc00::/7`) are refused, and a zoned address such as `[::1%25lo]` is refused outright. The
statuses: `400` for a link this box will not fetch or an address it will not reach, `400` for a page with no
text in it, `400` for a site that answered with an error, `413` past 5 MiB, `502` when the site did not answer,
`504` when it took longer than 10 s. The page is decoded by its own declared charset before extraction, because
a page read in the wrong encoding looks exactly like an extractor that failed.

A document's **voice** is the one its most recent narration asked for, whatever became of that job, because asking
for a voice is choosing it (D30); a document nobody has narrated has the default. `GET /documents/{id}` reports it
as `model` and `voice`, the list counts `narrated` and `duration_ms` in it, and `GET .../timeline` with no `model`
or `voice` answers in it. Naming either asks for exactly that, which is how a player looks at a voice it has only
just started.

## 3. Narration

`POST /api/v1/documents/{id}/narrate` takes
`{"voice": "af_heart", "model": "kokoro-82m", "chapter": 0, "route": "auto", "fresh": false}`, every field
optional (no body at all means the defaults, and no `chapter` means the whole document). `route` is `auto` (the
default: boxes first, paid fallback when they cannot answer, D35) or `paid` (the chapter entry from the start,
D55; the job is stored with it so retries stay on it). `fresh` asks for a new take of the named chapter (D56):
it requires `chapter`, records the chapter again even though it is already in the vault, and only makes the new
take current when the whole take is recorded, so a failure or stop leaves the old audio playing and the old take
stays in the vault. It answers `202` with `{"job": {...}, "created": true}` for a new job and `200` with the
existing one if the same request is already waiting or running. A request for something already in the vault
still returns a job; it finishes at once and spends nothing.

It is `400` for a model no entry in the chain serves, a voice or model name with characters it cannot have, a
route that is not `auto` or `paid`, a `paid` route when the chain has no chapter entry configured, `fresh`
without a chapter, or a chapter that does not exist; `404` for a document that does not.

`GET /api/v1/jobs/{id}`:

```json
{"id": "...", "document": "...", "state": "queued|running|done|failed|cancelled", "model": "kokoro-82m",
 "voice": "af_heart", "route": "auto", "fresh": false, "chapter": null, "attempts": 1, "done": 3,
 "total": 3, "last_error": "", "created_at": "...", "finished_at": null, "retry_at": null}
```

`queued` with a `retry_at` and a `last_error` means the voice boxes could not be reached and the job will try
again then (growing waits, eight attempts). `failed` is final and `last_error` says why: a voice the box does
not have, or the eighth failed attempt. `done` and `total` count speakable sentences, and a sentence that
repeats counts once for each place it appears, so a finished job always reads `done` of `total`. A line of
asterisks has nothing to say and is not counted.

`GET /api/v1/documents/{id}/jobs` lists what is narrating for that document, newest first:
`{"jobs": [{"id", "document", "state", "model", "voice", "route", "chapter", "attempts", "done", "total", ...}]}`. It is
only what is still to come, `queued` or `running`, because a player asks it to find the narration it was
following and to draw its progress (#48). A document with nothing under way answers `{"jobs": []}`, and a
document that does not exist is `404`. A job that has finished is not in the answer, so a client that needs to
know how one ended asks `GET /jobs/{id}` for it.

`GET /api/v1/jobs` is the same list for the whole library, newest first and in the same shape: every job that
is `queued` or `running`, whichever book it belongs to. The shelf asks it to say which books are being recorded,
so it is one request however many books there are, and a quiet box answers `{"jobs": []}`. Each job's
`document` says which book it is for.

`POST /api/v1/jobs/{id}/cancel` stops a job that has not finished and answers `200` with `{"job": {...}}`, its
state `cancelled` and its `finished_at` set. It stops between sentences, never mid-render, and every sentence
already recorded stays in the vault: the audio is a cache, so asking for the same narration again reuses all of
it and spends nothing on those sentences. `done` keeps the count it reached, which is how far a stopped job got.

A stopped job is not a failed one. It is not retried, it does not increment `attempts`, and `last_error` is left
empty, because nothing was refused and something was deliberately stopped. Asking twice is `200` with the same
job, so a client that lost an answer can simply ask again. It is `409` for a job that has already finished and
`404` for one that does not exist.

`GET /api/v1/documents/{id}/narration` says how far each chapter is recorded in the document's voice, for a
contents list: `{"model", "voice", "chapters": [{"idx", "chunks", "narrated", "duration_ms", "spent_micro_usd"}]}`. A chapter's spend is what the provider charged for its recording, in millionths of a dollar, zero when a box narrated it (D36). It is separate
from the document because it hashes every sentence, and opening a book should not pay for that. `narrated ==
chunks` is a finished chapter. `progress.chapter` is the chapter the saved sentence is in, so a client opens the
right one without knowing where each chapter's sentences begin; `PUT .../progress` answers with it too.

## 4. The timeline and the audio

`GET /api/v1/documents/{id}/timeline?chapter=0&model=&voice=`:

```json
{"chapter": {"idx": 0, "title": "...", "level": 1, "start": 0, "end": 70},
 "model": "kokoro-82m", "voice": "af_heart", "chunks": 3, "narrated": 3, "ready": true, "first_chunk": 0,
 "duration_ms": 2600, "audio": "/audio/assembly/<hash>", "audio_bytes": 71,
 "parts": [],
 "words": [[0, 3, 0, 200, 0, 0], [4, 8, 200, 400, 0, 1]]}
```

`first_chunk` is the document-wide index of the chapter's first speakable sentence, or `-1` for a chapter with
nothing to read. It is what a client needs to save a reading position in a chapter that has not been recorded
yet, where `words` is empty because there is no audio to time.

Each word is `[start, end, start_ms, end_ms, chunk, index]`: byte offsets into the document text, milliseconds
into the chapter audio, and the sentence number and the word's place in it, which is what `progress` takes.
Arrays rather than objects, because a long chapter has tens of thousands of words and repeated field names
would be most of the bytes.

`?text=1` adds the chapter's own slice of the document text as `text`, and `text_start`, the byte offset where
that slice begins in the whole text. The word offsets stay offsets into the whole text, so there is still one
coordinate space: a client subtracts `text_start` to index its slice. A reader asks for it once per chapter and
leaves it off its polls. JSON responses are gzipped for a client that sends `Accept-Encoding: gzip`.

**The timeline covers the narrated start of the chapter.** `narrated` of `chunks` sentences are ready, counting
from the first, and `audio` is exactly those; `audio` is null when none are. Audio with a hole in it would put
the highlight on the wrong word from there on, so the player starts on what exists and asks again as the job
advances. `ready` is `narrated == chunks`.

`audio` is a chapter joined from segments (`/audio/assembly/{hash}`) or a chapter recorded whole by the paid
fallback (`/audio/rendition/{id}`, D35). Both, and `/audio/segment/{id}`, serve the file with ranges (`206`,
`Accept-Ranges: bytes`), so a seek is a byte offset. The name is a content hash, so the file behind a URL never
changes and the response is `private, immutable`. The newest three assemblies per chapter are kept, because a
chapter that is still being narrated gets a new one each time it grows; a rendition is not pruned, because it
was paid for. So a client takes a newer file up when the one it is playing runs out, or when a seek asks
for a position past that file's end: replacing one mid-sentence restarts the audio.

`parts` lists a chapter the fallback recorded in more than one file, in play order: `audio` there is the first
part, and each part has its own `duration_ms`. The `words` milliseconds are continuous across the parts, so one
clock drives the highlight and the player switches source at a part boundary. It is empty for a joined chapter;
a set of parts that does not start at zero and reach the end is not a chapter and is not served.

A `503` from the timeline or an audio URL means a recording's file is missing from this box's disk and could not
be fetched from the vault either (`D63`). That is a cache miss, not corruption, and the answer is the vault, never
a second synthesis: when a recording is cold and the read-only vault token is set, the request fetches it from R2
(bounded at 20 s), writes it to the working set and answers normally.

## 5. Progress

`PUT /api/v1/documents/{id}/progress` takes `{"chunk": 2, "word": 5}`, both from 0, and answers `200` with
what was stored. It is `404` for a sentence the document does not have. The latest write wins, and the same
value comes back in `GET /documents/{id}` on any device.

## 5a. Appearance

How the reading pane looks, kept on the server so it follows her across devices (D29). A look is always all four
fields: `{"pill": "amber", "typeface": "atkinson", "text_size": 20, "line_height": 1.7}`. `pill` is one of
`amber`, `coral`, `rose`, `violet`, `sky`, `teal`, `green`, `chalk`; `typeface` one of `atkinson`, `lexend`,
`serif`; `text_size` 16 to 32 (px); `line_height` 1.3 to 2.2. Anything else is `400` with what is allowed.

| | |
|---|---|
| `GET /api/v1/appearance` | `{"appearance": {...}}`: the library's look, the default above until one is saved. |
| `PUT /api/v1/appearance` | A full look. `200` with it. |
| `GET /api/v1/documents/{id}/appearance` | `{"appearance": {...}, "own": true/false}`: what that document shows. `own` is whether it has a look of its own or follows the library's. |
| `PUT /api/v1/documents/{id}/appearance` | A full look for this document only. Answers as the `GET` does. |
| `DELETE /api/v1/documents/{id}/appearance` | The document follows the library again. Answers as the `GET` does. |

Deleting a document deletes its own look.

## 5b. Bookmarks

A bookmark is a sentence and a word within it, the same coordinate space a reading position uses (D37). It
lists in document order with the chapter its sentence is in. The sentence comes back as `text`, so a list can
show what a bookmark is on without loading a timeline. A bookmark's `note` is empty today: notes belong to
annotations (§5c), and the field is accepted only so the shape does not change under a client that fills it.

| | |
|---|---|
| `GET /api/v1/documents/{id}/bookmarks` | `{"bookmarks": [{"id": "...", "chunk": 2, "chapter": 0, "word": 5, "note": "", "text": "Call me Ishmael.", "created_at": "..."}]}`, in document order. `404` for a document that is not there. |
| `POST /api/v1/documents/{id}/bookmarks` | `{"chunk": 2, "word": 5, "note": ""}`. `201` with the bookmark and a `Location`. `400` for a negative or missing place, or a note over 2,000 bytes; `404` for a sentence the document does not have. |
| `DELETE /api/v1/bookmarks/{id}` | `204`, or `404` for one that is not there or is already gone. |

Deleting a bookmark is destructive to the bookmark only; a reading position is separate. Deleting a document
deletes its bookmarks by cascade, and never its recordings.

## 5c. Annotations

A highlight is a range of the document's text and an optional note. Offsets are UTF-8 byte offsets into the
canonical text, like every other position (D25). The client never sends a quote: the server fills it from the
text, so a stored quote is always something the document held. A row whose `text[start:end]` no longer equals
its `quote` (a reparse moved the text, #42) is returned with `stale: true` and is never dropped or hidden.
Highlights may overlap; the list is ordered by `start` then `id`. The colors are `sky`, `rose`, `green` and
`violet`, separate from the pill color.

Annotations are rows beside the text, never edits to it (D18 applied to marks). Deleting a document deletes its
annotations with it, and never its recordings.

| | |
|---|---|
| `GET /api/v1/documents/{id}/annotations` | `{"annotations": [{"id": "...", "start": 0, "end": 10, "quote": "Call me...", "note": "", "color": "sky", "stale": false, "created_at": "...", "updated_at": "..."}]}` in text order. `404` for a document that is not there. |
| `POST /api/v1/documents/{id}/annotations` | `{"start": 0, "end": 10, "color": "sky", "note": ""}`. `201` with the annotation and a `Location`. `400` for an empty or backwards range, an end past the text, an offset inside a character, a range or note over 4,000 bytes, or a color that is not one of the four; `404` for a document that is not there; `409` when the document already holds 5,000 annotations. |
| `PATCH /api/v1/annotations/{id}` | `{"color": "rose", "note": "..."}`, either or both. The offsets never move. `200` with the annotation; `400` for a bad color or an over-long note; `404` for a row that is not there. |
| `DELETE /api/v1/annotations/{id}` | `204`, or `404` for one that is not there or is already gone. |
| `GET /api/v1/documents/{id}/annotations.md` | One Markdown document, `text/markdown; charset=utf-8`. Chapters in book order, annotations in text order inside a chapter, chapters with none left out, bookmarks left out, and a stale annotation kept with `(the text has changed)` after its quote. |

## 6. The catalogue

`GET /api/v1/voices`:

```json
{"models": [{"id": "kokoro-82m", "timings": "word", "cost_per_audio_hour_usd": 0,
             "default_voice": "af_heart", "voices": ["af_heart", "am_adam"],
             "entries": [{"name": "host:8880", "online": true, "failures": 0, "open_until": null, "last_error": "",
              "timings": "word", "cost_per_audio_hour_usd": 0, "granularity": "sentence"}]}]}
```

`voices` is what the first reachable box has cached. If none can say, `voices` is empty and `voices_error`
says why; the answer is still `200`, so a player can offer the default voice and explain the rest. `entries`
is the chain in order with each entry's breaker state and its live health: `online` is the answer to a probe
made for this request (in parallel, bounded, and never counted against the breaker), so it is false for a box
that is asleep even when the breaker has never tripped. `open_until` set means that entry is being skipped
until then, and `failures` counts consecutive failures since the last success. Each entry also carries its
own catalogue row, because they are not all the same thing: a `granularity` of `chapter` is the paid
fallback, which is asked only when the boxes cannot answer.

`GET /api/v1/segments/{id}` is the recording's spec, size, duration and play count.

## 7. The system and updates

The app's half of the update handshake (D20, D42). The app never calls GHCR, never touches Docker and never
changes what the box runs: it writes one of two signal files and reads the three the host watcher leaves.
Every file is written to a temporary name and renamed into place. `GLIMMER_SIGNAL_DIR` names the folder; empty
means updates are managed on the box, and the Settings screen says so.

| | |
|---|---|
| `GET /api/v1/system` | `{"version": "r12.4f2a1c9", "updates_configured": true, "paid_voice": true}`. `paid_voice` is whether a chapter-granularity entry is in the chain, which is what the Book panel asks before offering the explicit paid switch. |
| `GET /api/v1/system/update` | `{"configured": true, "watcher": "alive", "heartbeat": "2026-12-13T11:58:00Z", "available": {…} or null, "result": {…} or null, "pending": false}`. `watcher` is `silent` when the heartbeat is older than 30 minutes (the tick is every ten), absent or unreadable; `pending` is a signal file waiting for the watcher. |
| `POST /api/v1/system/update/check` | Takes `{}` (a JSON object, so a form or a cross-site simple request is refused), writes `update-signal/check`, `202`. `409` while a request waits, `503` when there is no folder or it is missing. It changes nothing about the running box. |
| `POST /api/v1/system/update/apply` | Takes `{}`, writes `update-signal/requested` containing the single word `latest`, `202`. The same `409` and `503`. |

`available.json` is the watcher's answer to a check:
`{"current": "1c3d4e2f9a0b", "latest": "9f8e7d6c5b4a", "latest_digest": "sha256:…", "checked_at": "…",
"update_available": true}` (`current` and `latest` are the first twelve characters of the digest, not a version
string; the build stamp comes from `/api/v1/system`). `result` is what happened to the last run: `{"status": "ok|failed|skipped", "detail": "…", "target":
"…", "finished_at": "…"}`. Control characters are stripped from anything read from these files before it is
returned, because one raw tab makes the whole file invalid JSON.

## 8. The read-along client

The browser-side pieces every host needs to play a timeline are one shared package, `@autumnsgrove/readalong`,
in this repository at `packages/readalong` (D60). It is framework-agnostic ESM with type declarations and no
dependencies: the clock math (`wordIndexAt`, part offsets, `formatClock`), an audio controller that plays one
or more parts on one clock and reports the active word (`createReadAlong`), and the moving-word rectangles
(`boxesForRange`, `fillWordBoxes`). The host keeps its own reader, text normalisation, DOM source map, listen
endpoint and styling. It calls the package with a ready timeline whose words are code point offsets into its
own reader text and milliseconds, plus parts that point at the host's own audio proxy; it never hands the
package Glimmer's byte offsets and never gives the browser Glimmer's address or token. A host pins the package
by commit (`github:AutumnsGrove/Glimmer#<commit>&path:/packages/readalong`) and updates that pin only when the
contract moves. See `packages/readalong/README.md` for the call shape.
