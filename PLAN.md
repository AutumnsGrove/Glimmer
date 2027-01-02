# Glimmer

**A book that reads to you, and shows you where it is.**

Glimmer turns any medium into clean text, narrates it in a voice you chose, and moves a highlight over
each word as the audio plays. You read and listen at the same time, which is the thing that makes
reading possible on a bad attention day.

**Status:** S1, the player, is done: the reading pane, the transport, resume, and every screen at 390, 1024
and 1440. S3, the library, and S7, annotations, are done. S2, ingest, has txt, md, epub and the url pass in
Go; only OmniParser's golden fixtures are uncollected. S4, the voice box, has both boxes in the chain, the
paid fallback and parts for long chapters, live entry health, an explicit paid route and fresh re-narrates;
its failover drill and catalogue editor are parked for later. S10, the chrome redesign, is done and audited
(D62); S5, the vault, is under way with the app's cold fetch in (D63), and its working-set cap is the rest of it.
S6's remaining consumers, Polaris and the notebook app, follow. S8 is an idea, and S9's spike is done with its
design next. The plan is still the source of truth for **what** and **why**.
**Repo:** [github.com/AutumnsGrove/glimmer](https://github.com/AutumnsGrove/glimmer), public, MIT
**Port:** 8900, reserved 2026-12-07. Loopback only; `tailscale serve` is the only way in.
**Box doc:** [homelab/docs/glimmer.md](https://github.com/AutumnsGrove/homelab/blob/main/docs/glimmer.md)

---

## Why this exists

ElevenReader was, for a while, the best reading tool I had ever used. It took an article, a PDF or an
ePub, stripped it to clean text, read it aloud in a voice that did not sound like a machine, and
highlighted each word as it went. That combination — seeing the words and hearing them at the same
time — is not a convenience. With ADHD it is the difference between a book being readable and not. My
eyes can track the highlight, my ears carry the rhythm, and the two together hold attention that
neither holds alone.

Then the walls went up. Features moved behind a plan, hours got counted, and the thing that had felt
like a reading companion became a meter.

This is not a clone of that app, and it is not a subscription being dodged. It is the specific
mechanism that worked, rebuilt so it cannot be taken away: the parser is mine, the queue is mine, the
audio is on my own disk, and the voice engine can be a $6 container on a Mac next to me or a paid API
when I want a better voice for one chapter.

## Intake

Copied from `homelab/docs/project-start.md` §4, every line answered.

- **Name:** Glimmer, the working name Vesper until 2026-12-13 (#80). A glimmer is a small light in the
  dark, which is what the reading pane is for.
- **One sentence:** For Autumn, it turns anything she is reading into clean text, narrates it, and
  highlights each word in sync so she can read and listen at once.
- **Homelab doc:** `homelab/docs/glimmer.md`
- **Port:** 8900 (verified unallocated in the port map 2026-12-07; **still to be verified free on the
  box at install** — ochre took 8898 and Polaris holds 8899)
- **Backend:** Go. One static binary, `CGO_ENABLED=0`, the SvelteKit build embedded with `go:embed`.
- **Frontend:** SvelteKit, Svelte 5 runes, `adapter-static`, TypeScript strict. Phone first, and it
  has to be genuinely good on iPad and laptop too. Same pane, three widths.
- **Data:** the **text**, the **reading position** and the **audio** are all irreplaceable now. Text,
  chapter boundaries, resume positions, bookmarks and notes, plus every rendered segment of audio in
  the vault. Nothing that cost money or a slow Mac-minutes to produce is ever treated as scratch.
- **Backup:** its own R2 bucket, `glimmer-backups` (does not exist yet). Nightly: SQLite snapshot, the
  document text, and **every segment of audio**, because the vault is the point. 30 days of document
  versions, audio kept indefinitely, restore drilled before it counts.
- **Exposure:** loopback + `tailscale serve`. No exception.
- **Identity lock:** enforce `Tailscale-User-Login` for the player. Service consumers use a bearer
  token instead, one per consumer, so Harbor can ask for audio without pretending to be a browser.
- **Outbound calls:** `openrouter.ai` (optional, text-to-speech), the local voice box on the tailnet
  (optional), R2 for the vault, nothing else. No telemetry, no font CDN, no analytics.
- **Secrets:** `GLIMMER_OPENROUTER_KEY`, `GLIMMER_TTS_URL`, `GLIMMER_TTS_KEY`, `GLIMMER_TOKEN_<CONSUMER>`,
  the R2 credentials. In `~/Glimmer/.env`, mode `0600`. `doctor` reports present/empty/missing and
  never a value.
- **Models:** speech models only, via an OpenAI-compatible `/v1/audio/speech`. No LLM in the reading
  path, and no agent runtime in it either: see D12.
- **Irreversible actions:** deleting a document, purging a segment from the vault, clearing bookmarks.
  All confirmed, all reported with a byte count first. Nothing else in the UI destroys anything.
- **Limits (the first table of bounds):**

  | Bound | Value | Why |
  |---|---|---|
  | Upload size | 25 MiB | a large ePub, not a video |
  | Document text | 4 MiB normalised | about 700k words, beyond any single book |
  | Synthesis chunk | 900 characters | inside every provider's request limit with room |
  | Chapter audio | 4 hours | an absurd chapter is a bug, not a book |
  | Synthesis deadline | 90 s per chunk | long enough for a slow voice box, short enough to fail |
  | Concurrent jobs | 2 | a phone reading while the laptop queues |
  | Ingest deadline | 30 s per document | a URL that takes longer is being fought |
  | URL fetch | 5 MiB, 10 s, 3 redirects | SSRF-bounded |
  | API request body | 64 KiB | text is submitted by reference or as a document, not inline forever |
  | API page size | 100 documents | no unbounded list |
  | Local audio cache | 8 GiB, LRU by last played | the vault is R2, the disk is a working set |
  | Cold fetch | 20 s per chapter from R2 | a box on a slow connection, but bounded |

- **Mockups:** `mockups/` is the UI spec, and the player UI is built to match it (D26). Frames: reading
  (phone, iPad, laptop), the highlight itself at three widths, focus mode, voice picker, appearance,
  library (phone, laptop), add-a-thing sheet, resume prompt.
- **Meridian:** every day section. Vital: **build stamp**. Actions: start, stop, restart, update.
- **Post-boot check:** `check_docker_health` + `check_http http://localhost:8900/healthz`.
- **Cloudflare Worker:** no.
- **Licence:** MIT.

---

## What it is not

- Not a multi-user service. One person, one library, no accounts, no sharing.
- Not an audiobook store or a catalogue. No catalogue, no recommendations, no discovery.
- Not a reader that reflows PDFs faithfully. It extracts the prose and drops the layout, because the
  layout is not what gets narrated.
- Not dependent on one vendor. If a provider vanishes, the next one is a catalogue row.
- Not a model playground. No prompt box in the reading path.

---

## The shape

One process on the potato. It parses, chunks, queues, stores and serves. Synthesis happens either
inside that process (local `piper`), or over the network (a voice box on the tailnet, or an API).

```
                 ┌──────────────────────────────────────────┐
  epub ──────►   │  ingest      →  Doc{text, chapters}      │
  url  ──────►   │  normalise   →  one canonical string     │
  md   ──────►   │  chunk       →  sentence-sized units     │
  paste ─────►   └──────────────────┬───────────────────────┘
                                    │  insert jobs
                 ┌──────────────────▼───────────────────────┐
                 │  synth queue (2 in flight, resumable)    │
                 │   voice chain: local → api → fallback    │
                 └──────────────────┬───────────────────────┘
                                    │  audio + timings
                 ┌──────────────────▼───────────────────────┐
                 │  assemble: chapter MP3 (frame concat)    │
                 │            + timeline sidecar            │
                 └──────────────────┬───────────────────────┘
                                    │
                 ┌──────────────────▼───────────────────────┐
                 │  SQLite: docs, chunks, timelines,        │
                 │          positions, bookmarks            │
                 └──────────────────┬───────────────────────┘
                                    │  HTTP + audio range
                 ┌──────────────────▼───────────────────────┐
                 │  SvelteKit player                        │
                 │   audio.currentTime → binary search      │
                 │   → the word span under the cursor       │
                 └──────────────────────────────────────────┘
```

---

## The canonical text model

This is the one decision everything else hangs off, and it comes from OmniParser: **there is exactly
one normalised text string per document, and every position in the whole system is an offset into
it.**

```go
type Doc struct {
    Title    string
    Text     string     // normalised, the single source of truth
    Chapters []Chapter
}

type Chapter struct {
    Title string
    Level int      // 1 = chapter, 2 = section
    Start int      // byte offset into Doc.Text, inclusive
    End   int      // byte offset, exclusive
}
```

Chapter ranges index `Text`. Chunks index `Text`. Alignments index chunk text. Resume positions are a
chunk id plus a word index, which resolves back to `Text`. Bookmarks are the same. There is no second
representation and no coordinate conversion anywhere in the codebase.

**Normalisation is where the real work is**, and it is two layers, because only one of them can see
structure:

- **ingest**, which holds the document: strip site chrome, nav lists, "subscribe to continue", cookie
  walls and related-article blocks; strip page-number runs, running heads, footnote markers and TOC link
  dumps; drop blocks that are all reference markers or all punctuation.
- **`internal/text`**, which holds only a string: line endings, every kind of space, hyphenation across
  a line break (`exam-\nple` → `example`) and one blank line per paragraph in `Normalise`; then the
  spoken sidecar in `Speak`, where quotation marks, dashes, ellipses, ligatures and the measured
  abbreviations are handled.

Display keeps what the voice drops. Smart quotes, dashes and ligatures stay in the canonical string,
because that is what gets shown; `Speak` derives what the engine hears and maps every byte back. The rule
is unchanged: if it would not be read aloud by a person who knows how books work, it does not survive
normalisation.

---

## Voices

One driver interface, two implementations. Timestamp capability is **catalogue data**, not a branch.

The default voice is `af_heart`, the only voice the model grades **A**, and the one X1 was rendered and
judged in by ear (D16). A voice is part of a segment's spec, so a change of voice renders new segments
rather than replacing old ones.

**Measured throughput**, on the Air, one request at a time, all offsets exact at every size:

| Input | Audio produced | Time | RTF |
|---|---|---|---|
| 1,000 characters | 54 s | 11 s | 0.201 |
| 4,100 characters | 3 min 46 s | 43 s | 0.190 |
| 8,200 characters | 7 min 30 s | 89 s | 0.196 |
| 16,400 characters | 15 min 0 s | 3 min 23 s | 0.225 |

That is about 0.29 s of audio per word, so a 100k-word novel is roughly eight hours of audio and about
**1.6 hours of synthesis**. Rendering is cheap but not free, which is exactly why D9 keeps the audio and
D10 refuses to re-render a whole chapter for one word.

```go
type Driver interface {
    Name() string
    Speak(ctx context.Context, req Request) (Result, error)
}

type Result struct {
    Audio   []byte     // mp3
    Timing  *Timing    // nil when the provider does not give one
    Engine  string     // recorded per chunk, see below
    Model   string
    Voice   string
}
```

| Driver | What it talks to | Cost | Timings |
|---|---|---|---|
| `openai-speech` | any OpenAI-compatible `/v1/audio/speech` | whatever that endpoint charges | from catalogue |
| `piper` | a local exec on the potato | $0 | none, derived |

The `openai-speech` driver pointed at different base URLs is three different voice boxes:

| Target | Model | Per audio-hour | Timings |
|---|---|---|---|
| Voice box on the MacBook Air (ours) | `kokoro-82m` | **$0** | word, native |
| Voice box on the mini (ours) | `kokoro-82m` | **$0** | word, native |
| OpenRouter | `hexgrad/kokoro-82m` | ~$0.054 | word |
| OpenRouter | `bytedance-seed/seed-tts-3-0` | ~$1.14 | word |
| OpenRouter | `elevenlabs/eleven-v4` | ~$4.56 | word + character |
| potato, local | `piper` | $0 | none |

(At roughly 57,000 characters per audio-hour. The OpenRouter figure is measured, not estimated: a
3.6 s sentence billed $0.00005346 on `tokens_prompt`, so the price follows characters rather than
audio seconds. OpenRouter needs `timestamp_granularities: ["word"]` on the request or it returns
bare audio and no timings. Its output is VBR, which D5 cannot concatenate; see the known unknowns.)

**The chain.** An ordered list in config, tried in order, short-circuiting on the first healthy
answer:

```
1. MacBook Air voice box   (M2/16GB, Kokoro already installed, online most often)  $0
2. mini voice box          (M4/32GB, online far less often)                        $0
3. OpenRouter              (always there, costs a little)                          ~$0.06/hr
4. piper on the potato     (free, works with the internet down, worst voice)       $0
```

The two Macs are the same thing twice: Glimmer's voice box on the tailnet (D14). They are separate rows
only because they come and go on different schedules, and the Air is the one that is usually awake. The
Air runs it as a launchd LaunchAgent at login and serves it tailnet-only at
`https://autumns-macbook-air-2.taild95077.ts.net:8880`, so the one dependency in the free path that
nothing supervised now starts itself (`voicebox/README.md`).

Each entry gets a health probe and a **circuit breaker**: three consecutive failures skip that entry for
five minutes, so a sleeping laptop costs one timeout, not one per chunk. A tailnet box's probe deadline is
500 ms; the paid entry is not on the tailnet and gets a deadline of its own (3 s), because its speech
catalogue is 156 KB and takes about half a second over the internet, which a 500 ms LAN deadline refuses. What the
catalogue reports as an entry's health is a live probe, not the breaker's memory: a breaker that has not
tripped yet only means nobody has asked it recently, so `Online` must mean a probe answered and not merely
that no failure has been recorded. Every result records `engine`, `model` and `voice` on the chunk, because
a book whose chapters came from different engines is a real state and the UI should be able to say so out
loud.

**Speed is never bought twice.** Audio is always synthesised at 1.0× and the player uses
`playbackRate`. Changing speed mid-chapter is free and instant, and the highlight timeline is scaled
by dividing `currentTime` by the rate.

---

## Aligning words to audio

Two paths, one output shape: a list of `(wordStart, wordEnd, tStart, tEnd)` in chunk text offsets.

**Native.** The provider returns `characters[]` with per-character start and end times
(ElevenLabs family), or word times directly (Kokoro, Seed-TTS, Fish). Group characters into
words on whitespace and punctuation. Nothing to invent.

**Derived.** The provider returns audio only. We synthesise the timeline instead:

1. Chunk at **sentence** granularity, not chapter granularity — that is the whole trick. Each job is
   a 3 to 8 second sentence, so its total duration is known exactly.
2. Split sentences over ~40 words at clause boundaries (comma, semicolon, colon) so no job is long.
3. Distribute the measured duration across words weighted by syllable count, plus a per-comma pause
   allowance.
4. Store the derived timeline with `derived: true`.

A 15% per-word error inside a five-second sentence is under a tenth of a second, which the eye cannot
see. Chapter-level proportional distribution would drift and is not used.

**This is deliberately the fallback, not the foundation.** Both of the engines that will actually be
used return native timings. The derived path exists so a timing-less model (Gemini TTS, an OpenAI
voice, a future local model) does not silently break read-along.

---

## Playback

- Audio is **one MP3 per chapter**, assembled by concatenating MP3 frames directly
  (`mp3_44100_128` preferred, CBR, frames are self-delimiting and valid when appended at a constant
  bitrate and sample rate). No ffmpeg in the image, no transcoding, no gapless stitching problems.
  The assembled chapter file is a **cache**, not an artefact: it is rebuilt from segments in
  milliseconds by pure byte concatenation, so it can be evicted and remade without cost.
- Ranges are served with `http.ServeContent` so seeking in a 40-minute chapter is instant.
- The timeline sidecar is fetched once per chapter and binary-searched on `currentTime`. Highlighting
  is a class toggle on a `<span data-w>`; no layout moves, so no reflow and no jank.
- Only the chapters within a window of the playhead are rendered. A 400k-word document never puts
  half a million spans in the DOM.
- Space is answered by the `<audio>` element, not by a custom Web Audio graph. It works with a locked
  phone screen, with headphones, with CarPlay, and with the OS media keys, all of which a raw Web Audio
  pipeline breaks.

---

## The player, at three widths

The highlight is the product. Everything else is in service of it.

| State | What it looks like |
|---|---|
| Already read | soft tint behind the words |
| Current sentence | a slightly brighter band |
| **Current word** | a solid pill, the only high-contrast thing on screen |
| Not yet read | full-contrast text, untinted |

At every width: **tap a word to seek to it**, focus mode dims everything but the current sentence,
font size and line height are adjustable, and the current line stays in the middle of the viewport so
your eye returns to the same place.

| Width | Layout |
|---|---|
| Phone (~390) | one column, large text, transport pinned in the thumb zone |
| iPad (~1024, either orientation) | wider measure, floating transport, the best place to actually read along |
| Laptop (≥1280) | table of contents rail, reading pane, transport and voice on the right, keyboard shortcuts |

Accessibility is part of done, not a pass at the end: 44 px targets, visible focus rings, reduced
motion respected (the auto-scroll becomes a jump), state never carried by colour alone, axe clean on
every state.

---

## Data

SQLite, `modernc.org/sqlite`, WAL, one writer, file mode `0600`, append-only positional migrations.

```sql
docs(id, title, source_kind, source_ref, text, text_hash, word_count, created_at)
chapters(id, doc_id, idx, title, level, start_off, end_off)
chunks(id, doc_id, chapter_id, idx, start_off, end_off, text, seg_id)
segments(id, text, text_hash, spec_json, audio_path, bytes, duration_ms,
         sample_rate, bitrate, timing_json, timing_kind, created_at,
         last_played_at, play_count)
assemblies(chapter_id, spec_set_hash, path, bytes, built_at)
positions(doc_id PK, chunk_id, word_idx, updated_at)
bookmarks(id, doc_id, chunk_id, word_idx, note, created_at)
jobs(id, doc_id, chunk_id, state, attempts, last_error, claimed_at)
```

- `segments.id` is `sha256(text + spec_json)` — content addressed. The same sentence, in the same
  voice, in two different books, is one row and one file.
- `chunks.seg_id` is null until that sentence has been narrated, which is exactly what the queue
  fills in.
- `assemblies` is a **derived cache** of the concatenated chapter MP3, keyed by the ordered set of
  segment ids. Cheap to lose, cheap to rebuild.
- Audio blobs live at `~/Glimmer/data/audio/<hash[0:2]>/<hash>.mp3`. Hashed directories, no
  per-document folders, so a segment shared by two documents is not duplicated.

---

## The vault

Every segment of audio that has ever cost money or Mac-minutes is kept. This is the direct answer to a
soft rule that had it backwards (D8 said audio was disposable; D9 supersedes it): if a chapter came out
well, the thing worth keeping is not the text, it is the recording.

**What is kept, forever, without exception:** every `segments` row, its audio, and its timing. Nothing
is deleted automatically. There is no retention window on audio.

**What is disposable:** `assemblies`. A chapter MP3 is a byte concatenation of its segments and can be
rebuilt in tens of milliseconds, so it is a cache with an LRU cap, not a thing to protect.

**Where it lives.** R2 is the vault; the potato is a working set. That inversion is what keeps the
vault unbounded without the box's disk becoming the limit.

```
                 ┌────────────────────────────────────┐
  synthesis ───► │  segment (content addressed)       │
                 ├──────────────┬─────────────────────┤
                 ▼              ▼                     ▼
        local data/audio/   nightly rclone      assemblies/
        LRU working set     → R2 vault          LRU cache
        (8 GiB cap)         (authoritative)     (rebuildable)
```

- Nightly, and after every completed document, `rclone` syncs `data/audio/` to the bucket. Because
  paths are hashes, the sync is naturally incremental and deduplicating: an unchanged segment is a
  no-op, and an interrupted upload resumes.
- A segment missing locally is a **cache miss, not corruption**. The chapter request pulls it from R2
  (bounded at 20 s), writes it, and plays. The UI shows a spinner on a cold chapter and nothing on a
  warm one.
- Local eviction is by `last_played_at`, and never evicts the document currently open.

**What that costs.** At 128 kbps an audio-hour is about 57 MiB. R2 is $0.015 per GB-month with no egress fees.

| Vault size | Storage | Per month |
|---|---|---|
| 10 hours (one book) | 570 MiB | $0.01 |
| 50 hours | 2.8 GiB | $0.04 |
| 200 hours (about 20 books) | 11 GiB | $0.17 |

Keeping everything is genuinely cheap. That is why the answer is "keep everything" rather than a
retention policy.

**Restore.** A document needs its row, its text and its segment ids; the audio follows from those. The
drill: wipe `data/`, restore the SQLite snapshot, pull the segments back from R2, and confirm every
chapter assembles and every timeline still lines up. No re-synthesis, so no spend.

**Deleting.** Deleting a document is confirmed and removes the document, its chapters and its jobs.
Segment purge is a separate, explicit, confirmed action that first reports how many bytes it would
free and how many documents reference them. A segment referenced by another document is never
silently orphaned.

---

## The API, and the services it feeds

Glimmer is a narration service that happens to ship a player. The player is the **first client of the
public API**, not a special case with a private path behind it: the SvelteKit app calls the same
`/api/v1/...` endpoints any other service would call. That is the whole reason the API can be trusted
with a stranger's consumer later (D11).

Harbor already does the hard part of this problem — it saves a link and extracts its text for search.
Readwise Reader sells exactly this combination (saved reading, narrated with a word cursor) at about
$20 a month. Here, Harbor already has the library and Glimmer already has the player, and they are on
the same box.

```
POST   /api/v1/documents                 {text, title?} (a link arrives with S2)  → 201 new / 200 existing
GET    /api/v1/documents                 ?limit&cursor
GET    /api/v1/documents/{id}            doc, text, chapters, progress
DELETE /api/v1/documents/{id}            ?confirm=1 (without it: 409 and what would go)   keeps segments
POST   /api/v1/documents/{id}/narrate    {voice?, model?, chapter?}  → one job, 202 new / 200 already running
GET    /api/v1/documents/{id}/timeline   ?chapter&model&voice        words with start and end times, audio URL
PUT    /api/v1/documents/{id}/progress   {chunk, word}               resume sync
GET    /api/v1/jobs/{id}                 state, attempts, last_error, done of total
GET    /api/v1/voices                    the catalogue: models, capability, cost per hour, voices, entry health
GET    /api/v1/segments/{id}             spec, bytes, duration, play count
GET    /audio/assembly/{hash}            range-capable mp3, a chapter (or its narrated start)
GET    /audio/segment/{id}               range-capable mp3, one sentence
GET    /healthz                          status and version only
```

**Two doors, both explicit.**

| Caller | Credential | Why |
|---|---|---|
| The player, in a browser | `Tailscale-User-Login`, required | same identity lock as every other service here |
| Another service on the box | `Authorization: Bearer <token>` | Harbor should not have to forge a browser header |

Tokens are per consumer (`GLIMMER_TOKEN_HARBOR`), stored as a hash, revocable in one command, and
logged as the consumer name rather than the token. Loopback and tailnet only; `/healthz` stays exempt
from both doors so probes still work.

**Idempotency is the feature that makes this usable by a link saver.** `POST /documents` with text
that normalises to an existing `text_hash` returns the existing document with `200` rather than
creating a second one, and `narrate` with a spec that is already in the vault returns the existing
segments without spending anything. Saving the same article twice costs nothing and creates nothing.

**Consumers, in order.** Harbor, the new notebook app and Polaris all get the same headless
integration (D58): the host keeps its own reader and UI, and Glimmer supplies narration, audio and word
timings through the API; a small read-along client paints the highlight and drives audio without
injecting Glimmer chrome. Each host keeps its own database and stores a link row to the Glimmer document;
Glimmer's idempotent `POST /documents` and content-addressed audio are the shared library memory between apps,
so saving the same text twice in one app or across apps returns the same narration. What is still open is
the packaging of the client, how each host maps its rendered text to the document offsets, and how audio
streams are authorised (a host proxy or a signed URL); see D58.

---

## Slices

The house build order, with `X` in front of it on purpose: the sheet says the plumbing comes before
features, and the one thing that must not be discovered late is whether the read-along actually feels
right. So a one-day spike proves the feeling, then the plumbing lands, then the product slices.

| # | Stage | What it is | Status |
|---|---|---|---|
| X1 | Spike | Hit the Air's voice box and OpenRouter from Go, confirm the timestamp shapes, and get one paragraph highlighting against real audio in a throwaway page | done |
| 0 | Skeleton | `cmd/glimmer`, `internal/`, `web/`, embed placeholder, Makefile, lint, CI, the five docs | done |
| 1 | A way in | compose, Dockerfile, `install.sh`, `/healthz` with two fields | done |
| 2 | Update handshake | watcher copied from Warbler, digest pin, snapshot, rollback, `result` on every update run | done |
| 3 | Data layer | schema, migrations, `snapshot` subcommand, `doctor` | done |
| 4 | Meridian | tile, control target, observed unit, two post-boot checks, `homelab/docs/glimmer.md` | done |
| 5 | Backups | nightly R2, prune, restore drill | done |
| S1 | Player | paste text, pick a voice, synthesise through the chain, read along, tap a word to seek | done: the backend (`docs/API.md`), the reading pane and transport, resume, add-text, the library list, the voice picker, appearance, chapters, focus mode, the wide reader, bookmarks (D37), annotations (S7, D38, D39), the laptop shelf with delete (D40), the mini player and the phone's bottom navigation (D41), Settings and the app side of the update handshake (D42), and the audit: every screen and sheet at 390, 1024 and 1440, axe with no serious or critical violations, the 44 px sweep, 320 px and 200% text with no overflow, and visible focus rings |
| S2 | Ingest | txt, md, url, epub — Go, with OmniParser fixtures as goldens | txt, md, epub and url done; url is a hand-written `x/net/html` pass, chosen after measuring it against two readability ports (D34, `docs/spikes/2026-12-11-ingest-feasibility.md` §6); OmniParser's fixtures are still to collect |
| S3 | Library | add, list, resume across devices, bookmarks, delete | done: add, list and resume across devices; bookmarks (D37); the laptop's cover shelf, detail panel and measured delete dialog (U3, D40) |
| S4 | Voice box | The voice box (built, `voicebox/`) deployed to the Air and the mini, catalogue editor, circuit breaker, re-narrate a chapter | both boxes deployed and in the chain (`GLIMMER_TTS_URL=<Air>,<mini>`); the paid fallback is a chapter-granularity entry when `GLIMMER_OPENROUTER_KEY` is set (D35), and the parts for chapters past its context are in (D15, D35: migration 0005, shipped parts with one timeline); measurement and wiring are in `docs/spikes/2026-12-11-mini-voicebox.md`; the catalogue reports live entry health from a probe (#115); the paid entry has its own 3 s probe deadline, and a voice a box lacks cached falls through to the next entry (D54); a narration can ask for the paid voice explicitly (`route: paid`, D55); re-narrating a chapter records a fresh take and commits it whole (D56). Parked for later: the failover drill and the catalogue editor |
| S6 | A consumer | Headless read-along in host-owned readers (Harbor, the notebook, Polaris): Glimmer supplies audio, timings and word highlight, hosts keep their own UI; bearer-token door; shared narration memory with separate databases | under way: the bearer door (`D59`), Harbor's Listen reader (#165), the shared read-along client package (`D60`) and Harbor's switch to it (Harbor #170) are in and live-verified; Polaris and the notebook app are next, after the chrome redesign |
| S10 | The chrome | Everything outside the reading pane redrawn: the shelf, settings, shell and every sheet, in direction C (D62). The player is not touched | done: product and design context (`PRODUCT.md`, `DESIGN.md`) and the boards (`mockups/directions/`, D62), then one pull request each: `origin` on documents (#128), tokens and the shell (#129), the tinted shelf (#130), settings (#131), every sheet one anatomy (#132); the six superseded boards retired and the C stills re-rendered, and the audit: every redrawn screen and sheet at 390, 1024 and 1440, axe with no serious or critical violations, the 44 px sweep, 320 px and 200% text with nothing clipped, overlapped or off-screen, visible focus rings, reduced motion, and the copy rules read through. Quiet Text (`--text-3`) moved to `oklch(0.7 0.026 295)` to clear 4.5:1 on Lift |
| S5 | The vault | content-addressed segments, R2 as authority, cold fetch, nightly sync, restore drill, per-chapter rendition history | under way: the nightly backup, the restore drill and per-chapter takes were in earlier slices (D56); the app's cold fetch is in (D63), a recording the working set has evicted is fetched from R2 with the app's own read-only token (`GLIMMER_VAULT_*`), bounded at 20 s and never a second synthesis. Still to build: the working-set cap (evict by `last_played_at`, 8 GiB, never the open document) |
| R | Release | `v1.0.0` on a green main, notes, digest | not started |
| P | Polish | runbook, papercuts, remove scratch installs | not started |

The player is S1, ahead of the house's product stage, because S1 *is* the reason for the project and
X1 de-risks it first. S1 builds against the `/api/v1` endpoints rather than beside them, which is what
makes D11 true from the first commit instead of from the first external consumer. S6 is deliberately
ahead of S5 (D57): audio can be regenerated, a blackout before the vault is accepted, and real consumer
integrations size the contract before it is frozen. The vault (S5) lands once a consumer has exercised
the surface.

Everything at 0 through 5 is unchanged from the standard.

### S4, parked

Live entry health is in (#115), the paid path's probe deadline and missing-voice fallthrough are fixed
(D54), a narration can ask for the paid voice explicitly (D55), and re-narrate records a fresh take (D56).
The rest is deliberately parked and does not block S6:

1. **The failover drill.** Sleep the Air mid-book and confirm the mini carries; sleep both and confirm the
   paid chapter path answers (or that waiting is what it is supposed to do, once #50 is settled). Record
   the result in `docs/INSTALL.md`. This one needs the Macs.
2. **The catalogue editor.** Choosing which OpenRouter model narrates (Kokoro today, then ElevenLabs,
   Mistral and the rest, with their prices), instead of the model being fixed to Kokoro. Every model is a
   catalogue row already (D3), so this is a choice of which rows are configured and offered, not a new code
   path. Kokoro is enough for now; moved to the back of the line.

### After S6: read, annotate, cast

Three ideas that turn Glimmer from a narrator into the place she reads books. Nothing here is decided, so
no D-number is spent. Each has an issue with the feasibility notes (#58, #59, #60), and each is its own slice.

| # | Stage | What it is | Status |
|---|---|---|---|
| S7 | Annotations | Select text, get a custom chip menu (highlight, note, copy), keep the result as offset ranges in the one text string, export a book's annotations as Markdown for her Obsidian vault | done: the API, store and Markdown export (D38), and the reader's selection, floating menu, edit menu, note sheet, highlighted text and the marks list with its kinds (D39); mockups in `mockups/Annotate`, `Note`, `Marks`, `AnnotateLaptop` |
| S8 | Silent reading | A "read silently" mode in the same pane: audio and highlight off, an optional paged layout with an animated page turn that respects reduced motion | idea (#59) |
| S9 | Cast | Several voices in one book. A cast of characters, each with a voice, and a map of which lines each one speaks. A spike measures Jev first | spike done (`docs/spikes/2026-12-13-cast.md`): Jev read 88 to 100% of speakers on two chapters (97% on both with the whole chapter as the state) and flagged its misses; design next (#60) |

**Why they fit what exists.** The canonical text is one string and every position is a byte offset into it,
so a highlight is two offsets and a note, never a second coordinate space. A segment is already addressed by
`sha256(text + spec)` and the voice is in the spec (D10, D16), so a sentence can be spoken in a different
voice without a new storage model. The reader already draws text that has no audio, as the `raw` sentences
of a chapter that has not been narrated, so silent reading starts from a working pane.

**What each one costs, honestly.**

- *S7* is the smallest. The `bookmarks` table has existed since migration 0001 and nothing reads or writes
  it. Highlights need start and end offsets, which `bookmarks` does not have, so it is a new migration, and
  the reader needs a way from a text selection back to an offset for words that have no timeline yet. A
  reparse (#42) keeps the document's id while the text, and so every offset, can move, so an annotation
  keyed on the id alone would silently point at the wrong words. It stores its quoted text beside its
  offsets, and the reparse remaps annotations by that quote the way #42 remaps progress, or marks them
  stale: never silently misplaced, never silently dropped. Export is an
  endpoint that returns Markdown, which is also the first thing S6's bearer-token door can carry.
- *S8* is small if it stays in the one pane, and large if it becomes a second view. Position stays one
  offset. Pagination is the new part, and it has to survive the three widths (D31's layouts) and a change of
  text size.
- *S9* is the biggest and the only one that touches the pipeline. Four things have to change: the chunker
  never crosses a paragraph but a sentence can hold two speakers (`"No," said the Youth.`), so a chunk has
  to split at a quotation boundary; a job carries one voice (D23), so it has to carry a cast; the voice
  picker's "last voice wins" rule (D30) needs a cast to be the thing that was last chosen; and the paid
  fallback renders a chapter in one voice (D15, D35), so a cast book on that path is either one voice or
  refused, and that has to be said out loud. What does not change: one timeline, one chapter file, speed as
  `playbackRate`, and every voice a box serves at the same format, which D13 needs.

**Finding who speaks (S9).** Two shapes of book need two tools, and the cheap one comes first.

- A script, such as *The Courage to Be Disliked* (labelled Philosopher and Youth lines, an overview voice
  between them), is parsed deterministically. It costs nothing and sends nothing anywhere.
- Prose dialogue, such as *A Closed and Common Orbit*, is a classification problem: for each quoted span,
  which of these characters said it. Jev is a fit for exactly that. It is a decision model from TypeSafe
  that returns a choice among options she defines, with a probability for each, no generated text, and
  input-only pricing (about $0.042 per million tokens when measured on its release). It is reachable through
  `openrouter.ai`, which is already an allowed host, with `GLIMMER_OPENROUTER_KEY`. The text of a book leaves
  the box when it runs, so it is a thing she starts per document, behind a note that says so and an estimate
  of what it will cost, never something that happens on add. Same stance as #40.
- The result is a sidecar: the cast, and for each span a speaker and the model's confidence. The canonical
  text is never edited to carry it (D18). Low-confidence spans are shown to her to correct, and a correction
  is stored as hers and never overwritten by a re-run.
- A statistical or rule-based pass for prose is the free fallback worth measuring in the spike, but the
  expectation is that "said X" tags alone leave too many untagged lines to be enough.

**The spike has run** (`docs/spikes/2026-12-13-cast.md`, 2026-12-13, under half a cent): on two public-domain chapters with hand-written gold, Jev attributed 88 to 100% of quoted spans correctly depending on the chapter and the prompt shape (97% on both chapters with the whole chapter as the state, 100% and 88% with a window of paragraphs per span), every miss carried a confidence under 0.9, and a free rule-based baseline reached 92% on a tagged chapter and 75% on an untagged one. It also found that 68% of the sentence chunks in a dialogue-heavy chapter hold speech and narration together, so chunks must split at the quotation boundary. The rest of this paragraph is the plan the spike was written against.

**The spike comes before the design.** It follows the shape of X1 and the ingest feasibility spike: a
throwaway harness in `docs/spikes/`, a few real passages (one script, one prose novel, with her own
attribution as the gold), Jev's accuracy per span, how often a wrong guess has a low confidence, what a whole
book costs, and how long it takes. Only then does S9 get decisions and a design. Not built, and not in v1.

**Order.** S7, then S8, then the S9 spike. S7 comes first because it is the smallest, it is useful the same
day on the book she is reading, and the select-and-chip menu it builds is the one S8 and S9's correction
screen reuse.

---

## Decisions

Appended, never edited.

**D1 — OpenRouter as the speech provider, not ElevenLabs direct.** Settled 2026-12-07. ElevenLabs
direct is ~$10 per audio-hour at Pro. The identical model through OpenRouter is $4.56, and Kokoro
through OpenRouter is $0.06. It also means one key and one base URL for every model, and the same
client works against a free local server. Autumn does not want an ElevenLabs account at all.

**D2 — One OpenAI-compatible driver, not a driver per vendor.** Settled 2026-12-07. OpenRouter,
Kokoro-FastAPI, `openedai-speech`, and OpenAI itself all speak `/v1/audio/speech`. A vendor gets a
catalogue row; it does not get a code path.

**D3 — Timestamp capability is data, not logic.** Settled 2026-12-07. A model's timings come from a
catalogue table (`word` / `char` / `none`). The pipeline branches on the capability, never on a model
name.

**D4 — Chunk at sentence granularity.** Settled 2026-12-07. It is what makes derived timings accurate
enough to be invisible, it bounds the cost of a retry, and it gives resume granularity for free.

**D5 — Chapter MP3 by frame concatenation, no ffmpeg.** Settled 2026-12-07. The image stays
distroless and small, and single-file playback is gapless with instant seeking.

**D6 — Speed via `playbackRate`, never a re-synthesis.** Settled 2026-12-07. Changing speed must not
cost money or a queue wait.

**D7 — Derived timings are the fallback.** Settled 2026-12-07. Both real engines give native timings;
the derived path exists so a timing-less model does not break the product.

**D8 — Audio is not backed up.** Settled 2026-12-07. It is reproducible from text plus voice plus
model, and it is the largest thing on the box. Text, positions and bookmarks are backed up nightly.

**D9 — Audio is a vault. Supersedes D8.** Settled 2026-12-08. D8 reasoned from "the audio is the
biggest thing on the box", which was true and was the wrong thing to optimise. A rendition that came
out well is the expensive part: it cost credits or Mac-minutes, and it is the thing worth going back
to. Rendering is not free and is not guaranteed to be repeatable, so the recording is treated as
irreplaceable and backed up nightly alongside the text. Storage at 128 kbps is about $0.04 a month for
fifty hours, which is not a reason to throw away a good recording. Nothing is deleted automatically.

**D10 — Segments are the vault unit; chapter MP3s are a derived cache.** Settled 2026-12-08. A segment
is one sentence's audio, content-addressed by `sha256(text + spec)`. That gives three things at once:
deduplication across documents, a re-render that only re-synthesises the sentences that actually
changed, and a chapter file that can be thrown away and rebuilt by byte concatenation in milliseconds.
Storing per-chapter recordings instead would make a one-word fix cost a whole chapter.

**D11 — The REST API is the only surface, and the player is its first client.** Settled 2026-12-08.
The SvelteKit app consumes the same `/api/v1` endpoints an external consumer would, so the contract is
exercised on a phone every day rather than being a guess that only gets tested when Harbor arrives. No
private internal path, no second implementation.

**D12 — No agent runtime in the narration path.** Settled 2026-12-08. Nova is a good harness and
Sepia correctly embeds it for a conversational turn, but narration is the opposite shape of problem:
the steps are known, fixed and cheap, and nothing needs deciding. An agent loop would add
nondeterminism (which breaks content-addressed dedupe), planning tokens (which would cost more than
the audio), and round-trip latency between every sentence. Where an agent genuinely fits is **cleanup
assist**: a page the normaliser cannot crack, or an ePub with no chapter structure, where a bounded
model pass runs once per document and its result is stored as the document text. Optional, cached,
never in the reading path, and not in v1.

**D13 — Prefer 128 kbps CBR, and record what was actually produced.** Settled 2026-12-08. The vault is
permanent, so the audio has to hold up on decent headphones. Ask the engine for `mp3_44100_128`, but
store the real sample rate, bitrate and channel count rather than assuming, because a local Kokoro box
may not offer a choice. Formats are never mixed inside one chapter (D5 depends on it).

**D14 — The voice box is a service we own, not the Kokoro-FastAPI container.** Settled 2026-12-08,
from the probe in `docs/spikes/2026-12-08-kokoro-probe.md`. Kokoro's own duration predictor emits
per-token start and end times, which is the product's main feature, and Kokoro-FastAPI only exposes
those words on `POST /dev/captioned_speech`, a debug endpoint with undocumented fields. Its documented
surface gives chunk-level timing, and the container is CPU-only on arm64 while the Air's Metal path
runs at RTF 0.20. So `voicebox/` is a small FastAPI service over the `kokoro` package: the OpenAI shape
on `/v1/audio/speech` for any client, and the same audio plus native word timings on
`/v1/audio/speech/timed` for us. It stays a separate process on a separate machine, so the potato is
still one Go binary. The cost is that we maintain it. The benefit is that the timings are ours, on a
documented path, instead of on a `/dev` endpoint. `openai-speech` still sees it as one base URL, which
is what keeps D2 true.

**D15 — OpenRouter renders at chapter granularity, never per segment.** Settled 2026-12-08, from X1.
OpenRouter's kokoro does return word timings, but its MP3 is VBR with a Xing frame: 142 frames across
13 bitrates from 8 to 160 kbps on the sentence measured, against our box's 151 frames at a single 128.
There is no bitrate parameter, so a segment from that path cannot be appended frame-wise, and D5 is
what makes chapter assembly cheap. Rather than add an encoder back into the pipeline or write frames
that only mostly work, the fallback asks for a whole chapter in one request and stores it whole. D5 is
never asked to hold on that path. The price is that a chapter rendered through OpenRouter has no
per-sentence segments, so a one-word fix re-renders the chapter, and a retry re-charges it. That is
acceptable because this path only happens when both Macs are asleep, it returns native word timings
anyway, and it costs about $0.054 per audio-hour. Everything the local box renders stays
sentence-granular and deduplicated.

Two ceilings on that path, both measured: Kokoro through OpenRouter has a context of roughly 4.1k
tokens, about three thousand words, so a long chapter does not fit in one request; and the response is
VBR, so two parts of one chapter cannot be appended either. A chapter that overflows therefore has to
be stored as shipped parts the player walks through, not as one file. The local box has no such limit:
it splits internally, and a 1,224-word chapter came back with every offset exact and a timeline ending
0.3 s before the audio did, at RTF 0.198.

A third ceiling, measured 2027-01-02 and the tightest: only one provider behind OpenRouter, DeepInfra,
returns word timings for Kokoro, and it refuses more than 10,000 characters with a 400.

**D16 — The default voice is `af_heart`.** Settled 2026-12-08. It is the only voice Kokoro grades **A**
(`af_bella` is A−, and the model has no A+), it was already cached on the Air, and it is the voice the
X1 paragraph was rendered in and judged good by ear. The voice is part of a segment's spec, so changing
it later renders new segments rather than replacing old ones; pinning it now avoids a vault split
between two voices nothing distinguishes.

**D17 — Kokoro narrates everything; OpenRouter is a fallback and nothing else.** Settled 2026-12-08,
from the shootout in `docs/spikes/2026-12-08-voice-shootout.md`. Thirteen other models were rendered
through OpenRouter and only six returned word timings at all: Kokoro, the three ElevenLabs, and two
Fish. The other eight (Seed, MiniMax, Orpheus, Deepgram, Voxtral, Qwen3-TTS, MAI Voice) fail the
request outright with `404 No endpoints found that support timestamp_granularities word`, which
rules them out before price is even mentioned. Of the six that qualify, Kokoro is $0.054 an
audio-hour against Fish's $0.55 to $1.42 and ElevenLabs' far more, it runs on hardware we own with
no router in the path, and it won by ear against drama-3. So the catalogue keeps one row per Mac
that matters, and OpenRouter stays for the case where both Macs are asleep. This is not a limit on
the driver: the interface still takes any OpenAI-shaped provider, and a better model later becomes
a catalogue row. It is a statement about what v1 actually uses.

**D18 — Direction is a sidecar, never text.** Settled 2026-12-08. An optional pass may add delivery
direction so narration is not uniform, and drama-3 showed both channels working: its `instructions`
field changes the performance without touching the text, and inline `[laughing]` / `[whispering]`
are performed and stripped from the word list. Parentheses, angle brackets and `laughing:` are read
aloud instead, and `[emphasis]` did nothing audible. The rule that follows: the canonical text is
never edited to carry direction, because a tag changes both `sha256(text + spec)` and every
character offset in the document. Direction lives beside the text as a per-sentence annotation that
a capable driver may use and an incapable one may ignore, exactly like the timings capability. Not
built, and not in v1.

**D19 — The container shares the host's network, and the install pins a digest.** Settled 2026-12-09,
with stage 1. The process refuses to bind anything but loopback, and that refusal is in code rather than
in an install document, so a published port is not available: mapping one would mean the process binding
`0.0.0.0` inside the container, which is the exact shape of the accident the check exists to prevent. The
compose file therefore runs with `network_mode: host`, the listener stays on the host's loopback, and
`tailscale serve` is still the only way in. The image is distroless, so there is no shell and no `curl` to
probe with: the health check is `glimmer healthcheck`, a subcommand that asks `/healthz` and exits
non-zero when nothing answers, which also means the check cannot drift from the endpoint. And the
installer pins what it actually pulled, writing the digest into `GLIMMER_IMAGE` in `.env`, so a first
start is reproducible and stage 2's watcher has one line to rewrite rather than a policy to invent. CI
builds for both architectures and the box still never compiles.

**D20 — The watcher is Warbler's, with the snapshot guarded and the busy wait dropped.** Settled
2026-12-09, with stage 2. The script is a copy rather than a fresh design because the risky part of an
update is the order of the steps, and that order has already been drilled once on this box. Three things
change. The snapshot only happens when there is a database file to snapshot, because stage 2 lands before
the data layer exists: the guard is the file, not the version of the binary, so the same script is
correct on both sides of stage 3 and a snapshot that fails while both are present still stops the update
before anything has changed. The busy wait is gone: Warbler waits for an upload, and Glimmer has no
uploads, keeps its text in the database, and addresses audio by its text (D10), so an interrupted queue
run costs a re-synthesis that is already paid for. The one real cost of a badly timed restart is a
chapter rendered through a paid provider (D15), so the operator chooses the moment until the queue gives
the watcher something to wait on. And the app-side half of the handshake is deliberately not built here:
the watcher installs, runs, rolls back and writes its result, while the Settings screen and the endpoints
that write `check` and `requested` arrive with the API in S1, the same slice that first has a request to
make. Nothing about the app's inability to touch Docker changes in between.

**D21 — Migrations run at start, and `doctor` only ever reports.** Settled 2026-12-09, with stage 3. The schema
is applied when the server opens the database, before the listener, so no request is answered against half a
schema and an update that brings migrations has applied them by the time the health check answers. `doctor` is
the opposite kind of thing: it opens the database read-only, never migrates, never repairs and makes no network
calls, so inspecting an installation cannot be the act that changes it, and a report can be pasted into an
issue without carrying a key. The consequence is that a database whose version is ahead of the build is a
failure in `doctor` with the remedy in the detail ("start the current image"), rather than a silent
migration. That case is reachable on purpose: the update watcher can put an older image back beside a newer
database, which is why it takes the snapshot first and restores it before the older binary starts. The voice
box probe stays out of `doctor` and belongs to the voice chain in S4, where the code that needs it lives.

**D22 — The backup is a host job, it copies the vault and never syncs it, and the bucket is the project's
own.** Settled 2026-12-09, with stage 5. Three choices, each cheap to overturn.

*On the host, not in the app.* The image is distroless: no rclone, no shell, and no business holding
credentials that can write to the vault. So the job is a systemd timer beside the update watcher, running
the same two things a person would by hand: the app's own `snapshot` subcommand, then rclone. The app gains
nothing, which also means a compromised app cannot reach the bucket at all.

*Copy, never sync.* The local audio tree is an LRU working set and R2 is the authority (the vault section),
so `rclone sync` would delete from the bucket every segment the box had evicted. `copy` is the only verb
that is safe in that direction, and `deploy/backup/test.sh` fails if the word `sync` appears.

*Its own bucket, its own token.* `glimmer-backups`, and an R2 token scoped to that one bucket, per the
house rule that a project does not share a prefix. The consequence worth knowing: `rclone lsf r2glimmer:`
lists buckets and therefore answers 403, because listing buckets needs an account-wide permission the token
does not have. Every path names the bucket. The keys live in the deploy user's rclone config rather than
`~/Glimmer/.env`, because the container does not read them; when S5 needs the app to fetch a cold segment,
that is a second, read-only credential with its own line, not this one.

*Thirty daily snapshots, and no retention on audio.* The text changes and the audio does not: keeping every
version of a database that is mostly rows for documents already in the vault buys nothing, while deleting a
rendition cannot be undone by re-running anything. So `db/` keeps 30 and `audio/` keeps everything.

**D23 — A job is one narrate request, and a sentence is a segment, never a job.** Settled 2026-12-09, with
S1. The first schema had `jobs.chunk_id`, which reads as one job per sentence, and `chunks.seg_id`, which
reads as one recording per sentence. Both are wrong for what the rest of the plan needs. A job per sentence
turns a novel into twenty thousand rows the queue has to claim one at a time, and the intake's "two
concurrent jobs" would then mean two sentences. So a job is a document (or one chapter) in one voice
(`jobs.spec_json`, migration 0002), the two workers each take one, and the sentences inside it are skipped
when their segment already exists. That is also what makes a restart cheap: the process dies, the job is
put back in the queue at the next start, and every sentence already in the vault costs nothing the second
time, because a segment is addressed by its content (D10) and no counter has to survive the crash.
`chunks.seg_id` stays in the schema and stays null. A chunk narrated in two voices has two segments and the
column holds one, and since the id is `sha256(text + spec)` the join is computed rather than stored. Two
jobs over the same sentence share one synthesis call in flight, so overlapping requests cannot pay twice.
Mine, with the reasoning, and cheap to overturn: nothing outside the store and `internal/narrate` knows.

**D24 — The chain in S1 is voice boxes only, and the breaker is the plan's numbers.** Settled 2026-12-09.
The chain is the ordered list with the 500 ms probe and the three-failures, five-minutes breaker, and it is
built in S1 because the gate runs against the Air and the mini sleeping. What is not in it is OpenRouter and
piper: D15 says OpenRouter renders whole chapters and cannot be appended per sentence, which is a different
shape of entry (a chapter that arrives in parts) and belongs with S4's catalogue, and piper has no timings
and needs the derived path (D7). The chain takes any `Driver`, so both are an entry later and not a change
here. The config is one variable: `GLIMMER_TTS_URL`, the voice box addresses in the order they are tried,
separated by commas. A request one box refuses (an unknown voice, an empty input) stops the chain instead of
moving on, because the next entry may cost money and would refuse it too; a request the whole chain cannot
answer retries with a growing wait, up to eight attempts, and then fails with its last reason.

**D25 — What the API does that the plan's sketch did not.** Settled 2026-12-09. Four deliberate departures,
all recorded in `docs/API.md`. *Offsets are UTF-8 byte offsets* into the document text, as the whole system
has always had them, and the player converts to UTF-16 indexes once per document; a second offset space on
the server to spare the client that one pass would be the coordinate conversion AGENTS.md rules out.
*Narrate returns one job*, not a list of job ids, which follows from D23. *The timeline covers the narrated
start of a chapter*: audio with a hole in it would put the highlight on the wrong word from there on, so the
chapter file is built from the leading run of sentences that exist, and the player can begin before the rest
are rendered; each new length is a new content-addressed file and the newest three per chapter are kept.
*A pasted document may be 8 MiB*, not the 64 KiB the intake gave every request, because it is the one request
that is a book; every other body keeps 64 KiB. Not built, on purpose: the bearer-token door (S6, when
Harbor is the first caller who needs it), and the app side of the update handshake that D20 put in this
slice, which is its own pull request.

**D26 — The mockups are the UI spec, and the player is built to match them.** Settled 2026-12-10, from the
mockups in `mockups/`. The frames in the intake were drawn before any code, so the player UI in S1 and the
screens after it align to them, and a deviation changes the mockup in the same pull request as the code,
so the two never drift apart. What the mockups decide, beyond the layout in the player section above:
*dark only*, with no light theme, which is a separate piece of work if it is ever wanted; *type* is
Atkinson Hyperlegible for reading and titles, Lexend for the interface and Asimovian as an occasional accent
(the wordmark and a few screen titles), and the mockups load them from Google Fonts only because a canvas
cannot do otherwise, so the app bundles them (no third-party font at runtime, per `AGENTS.md`) and checks
each licence when it does; *the pill color is a setting*, one of eight (Amber, Coral, Rose, Violet, Sky,
Teal, Green, Chalk), chosen once or per document, Amber by default, with the same dark text on every one so
contrast never depends on the choice, which makes it a stored preference and not a theme; *an Appearance
screen* holds that choice with the typeface, text size and line spacing; *every control is at least 44 px*,
sliders and the seek bar included, with state never carried by color alone; and *the UI never names a
machine*, so the voice picker says "Voice box" and "Second voice box" and the catalogue, not the UI, knows
which Mac is which. Not drawn yet, and so not covered by this decision: Settings and the update handshake
(D20), bookmarks, and the cold-fetch spinner for a chapter coming back from the vault.

---

## Known unknowns

- **Kokoro's timings are native and verified.** The Air's model emits per-token `start_ts` / `end_ts`
  from its own duration predictor, so the Mac paths are `word` and `derived: false`. See
  `docs/spikes/2026-12-08-kokoro-probe.md`. Kokoro-FastAPI, if it is ever used, only exposes those
  words on a `/dev` endpoint, which is why the box is ours (D14).
- **Kokoro is not deterministic, so a re-render is a different recording.** Same text and voice give
  the same duration and the same timings but a different waveform. Dedupe is unaffected, because D10
  addresses a segment by `sha256(text + spec)` and never by a hash of the audio. It does mean "the
  audio is reproducible from the text" is false, which is the measured reason D9 holds.
- **Free space on the potato is measured as of 2026-12-09.** 233 GB on the eMMC, 189 GB free, so the
  8 GiB working set is about four percent of what is available and the cap stands as written. The vault
  makes this less urgent than it was, because the disk is a working set rather than the whole library.
- **Cold-fetch latency from R2 is unmeasured.** A chapter is about 4 MiB at 128 kbps, which should be a
  couple of seconds from R2, but it happens on the potato's connection and is in the playback path for
  a chapter nobody has opened in a while.
- **Whether the Kokoro boxes can produce 128 kbps at all.** The Air's box writes constant-bitrate
  128 kbps mono MPEG-2 Layer III at the model's native 24 kHz, with no Xing frame, so a 44.1 kHz
  `mp3_44100_128` is not what actually comes out. D13 says record what was actually produced, and the
  answer is 24 kHz. That is a quality ceiling rather than a blocker.
- **How the headless client travels between hosts is undecided.** The goal is settled (D58: hosts keep
  their own reader and UI; Glimmer supplies audio, timings and highlighting without chrome), but the
  packaging of the client, the text-offset mapping per host and the audio-authorisation flow are not.
- **The Macs sleep, and one of them sleeps a lot, and the awake one is busy.** Both are dependencies
  for the free path only, and the chain falls through to OpenRouter within one timeout each. The mini
  is online far less often than the MacBook Air, which is why the Air comes first in the chain. The
  Air is not a quiet box either: at probe time it had a runaway Bluetooth daemon on one core and 11 GB
  of swap in use, which moved Kokoro from RTF 0.20 to 0.36. Sleep policy is not changed for this;
  documented as a known gap instead.
- **The Air's Kokoro is ours now.** Probed 2026-12-08; see `docs/spikes/2026-12-08-kokoro-probe.md`
  and D14. It has been a launchd service served over the tailnet since 2026-12-08, so "the Macs sleep"
  is now the only way it is ever missing.
- **Some text cannot be spoken as written, and the list is shorter than it looked.** Measured against
  the engine's own g2p (docs/spikes/2026-12-08-g2p-stress.md): money and numbers already read correctly
  (`£12.99` is "twelve pounds and ninety nine pence", `1972` is "nineteen seventy-two"), so they are not
  expanded. What does fail is quotation marks passed through as glyphs, ellipses read as dots rather than
  a pause, and a measured set of abbreviations that are unknown or say the wrong word (`St.`, `Nov.`,
  `Co.`, `Gen.`). `internal/text` builds the sidecar the note asked for: the canonical text stays the
  only coordinate space, the spoken text is derived beside it, and a piece table maps every byte back.
  Unknown *names* still produce the unknown token and need a lexicon or a fallback, which is not v1.
- **MP3 frame concatenation is exact only at constant bitrate and sample rate.** The chunker must pin
  `output_format` per document and refuse to mix formats within a chapter.

---

## Definition of done

- [ ] Paste text on a phone, hear it, and watch the cursor track the audio without drifting.
- [ ] Tap any word and the audio jumps to it.
- [ ] An epub and a URL both ingest to clean text with no chrome, no page numbers, no hyphen breaks.
- [ ] Put the phone down mid-sentence, open the laptop, and land on the same word.
- [ ] The voice chain survives the mini going to sleep mid-book.
- [ ] A chapter is deleted from the local disk, requested again, and rebuilt from the vault without a
      single synthesis call.
- [ ] The same sentence narrated twice, in two documents, is one segment on disk and one row.
- [ ] A restore drill pulled a whole document back from R2 and every timeline still lined up.
- [ ] Harbor, or a shell script standing in for Harbor, narrated a saved link through the public API
      with a bearer token and nothing else.
- [ ] `/healthz` returns exactly `status` and `version`, in single-digit milliseconds.
- [ ] `doctor` names each check and passes on the box.
- [ ] Meridian tile green, four buttons work, audit log has a receipt.
- [ ] Nightly backup ran, and a restore into an empty directory matched counts.

**D27 — The first player build, and four calls Autumn made.** Settled 2026-12-10. The player is built in
pieces, each its own pull request: the reading pane and transport first (paste, narrate, read along, tap a
word, resume), then the library, then the voice and appearance screens. Autumn's answers to the questions the
mockups raised: *fonts are bundled* (Atkinson Hyperlegible, Lexend and Asimovian from `@fontsource`, all
SIL OFL 1.1, Latin subsets, self-hosted by Vite with inlining switched off so the CSP's `font-src 'self'`
holds), and `docs/STANDARDS.md` section 5 is corrected to say so; *pill color, typeface and size are server
settings*, not `localStorage`, so they follow her across devices, which makes them a new table and endpoints
and is the next piece after the library, not part of the reading pane; *the Add sheet shows all three tabs*,
with link and file marked as arriving soon until S2; *the library list gets `chunks` and `progress` and a
`duration_ms`*, the last null until a chapter has been narrated, because a duration cannot be known before
the audio exists. Two build facts worth keeping: SvelteKit 3 has no `$lib`, so the frontend imports
`#lib/...` through `package.json` `imports` and writes the file extension; and the word lookups in
`web/src/lib/timeline.ts` are plain TypeScript that Node runs directly, so the frontend tests need no
framework (`pnpm run test`, in `make web-check`).

**D28 — What the library's words mean.** Settled 2026-12-10, by the build, where D27 left it open. The list
reports `source`, `chunks`, `narrated` and `duration_ms` for the default voice (D16), and `library.ts` defines
the shelf's words from them. *Narrated* is every chunk done: recorded, or with nothing to say. *Reading* is a
saved position that is not in the last chunk, and *Finished* is one that is. *Pasted* is `source = paste`.
*Links* is left off the pills until S2 gives a document that source. A document narrated only in another voice
reads as not narrated until the voice picker lands. Continue is the unfinished document read most recently.
The mini player and the bottom navigation wait for the voice and settings slices: they need a player that
outlives the route and screens that do not exist yet.

**D29 — Appearance is global rows plus an optional per-document override.** Settled 2026-12-10, taking the
handoff's recommendation for the question D27 left. A `settings` table (key and JSON) holds the library's look,
and `doc_appearance` holds a document's own, which is what the board's "Only for this document" switch means:
a row means it has its own look, no row means it follows the library. A look is always all four values (pill,
typeface, text size, line spacing), validated by `internal/appearance`, so a stored row is never half a thought
and the server can refuse a value the board does not offer. The server resolves override-else-global so every
device agrees. A stored value that no longer validates falls back to the default rather than stopping the
reader from drawing. The color names are the server's; the oklch values behind them are the frontend's.

**D30 — A document is read in the voice it was last narrated in.** Settled 2026-12-10, in the build of the
voice picker. There is no voice setting to store: choosing a voice *is* asking for a narration in it (D11, D16),
so the job row already records the choice, on the server, for every device. `docSpec` reads the document's most
recent job for its model and voice, whatever state it ended in, and falls back to Heart. The document, the
list's `narrated` and `duration_ms`, and a timeline that names no voice all follow it. This settles D28's open
caveat: the list no longer measures against Heart when a book was read in another voice. A new voice renders
new audio from where she is and leaves the old recordings alone (D10), so going back is free.

**D31 — Chapters: one timeline each, narrated as asked, and the next one follows.** Settled 2026-12-10. The
player shows one chapter at a time, because a chapter is one timeline and one audio file (D5), and the layout
draws only that chapter's span of the text. Listen narrates the chapter on screen, not the book, because a book
is hours of synthesis nobody asked for; the contents sheet's "Narrate the rest in Heart" is the explicit way to
ask for it. When a chapter finishes and the next exists, the player opens it and narrates it first if it has
nothing, so a long listen is not interrupted by a tap. A saved position names its chapter, so a book reopens
where she was. How far each chapter is recorded is its own endpoint, not part of the document, because it hashes
every sentence. The contents are a sheet on a phone and an iPad and a permanent rail on a laptop, drawn from the
one list.
Pastes still have one chapter (D-ingest, S2), so the tests build a two-chapter document the way ingest will.

**D32 — Deleting waits for S3, on purpose.** Settled 2026-12-10, on noticing the shelf has no way to remove a
document. The API has had the endpoint since S1: `DELETE /api/v1/documents/{id}` answers `409` with
`would_remove` (chunks, words, text bytes) and only acts with `?confirm=1`, and it never removes recordings,
because text is owned and audio is a cache (D10, S5). What is missing is the screen: the shelf has no delete
affordance, which is a gap in S1's library rather than an accident. It lands with S3's library work, next to
bookmarks and the rest of what a shelf does to a document, so the confirmation it needs is designed once, with
the mockup, rather than improvised here.

**D34 — A pasted link is read by a hand-written pass, not a readability dependency.** Settled 2026-12-11, after
measuring three extractors on ten real pages of different shapes (`docs/spikes/2026-12-11-ingest-feasibility.md`
§6): the hand pass kept 29 of 30 gold passages and no chrome, `ryanfowler/readability` 27 and one, the readeck
fork of `go-shiori/go-readability` 26 and none, and all three were within 30 ms of each other. `STANDARDS.md` §1
says a dependency has to earn its place, and none of them did: the hand pass is `internal/ingest/url.go`, it
uses `x/net/html`, which the epub reader already needs, and it adds no module. The measurement's own bias is on
the record — the hand pass had ten pages of feedback in the session that wrote it and neither port was tuned —
so the harness (`docs/spikes/ingest/cmd/extractcmp`) is kept, and the next page that reads wrong is added there
rather than argued about. Reopen this if the hand pass starts missing pages we care about; the swap-in is one
module and a `ReadURL` that returns the same chapters.

**D33 — Focus mode is per tab, not a saved look.** Settled 2026-12-11, in the build of U1. Focus dims every
sentence but the current one and keeps the pill on the current word. It is a view, not a look: it lives in
`sessionStorage`, so it lasts for the tab and is gone when the tab closes, and it is never a server setting. A
saved preference would follow the reader to every device, and a phone would open dimmed because the laptop was
left in focus. `F` toggles it, `Esc` and the visible "Leave focus" control leave it.

**D35 — The paid fallback is a chapter-granularity entry, and its audio is a rendition.** Settled 2026-12-12, in
the build of "a voice that is always there". D24 kept OpenRouter out of the S1 chain because D15 gives it a
different shape; this is that shape arriving, in three parts.

*One entry, chapter-shaped.* The driver serves the same model and voice spec the boxes do (`kokoro-82m`,
`af_heart`), so a document's spec does not change with the machine that happened to answer. It joins the chain
only when `GLIMMER_OPENROUTER_KEY` is set, because audio is never sent to a provider that is not in the config
(AGENTS.md), and an entry that cannot authenticate is not a fallback. The chain asks its sentence entries for a
sentence and its chapter entries for a chapter, and never mixes the two: a sentence sent to the paid entry
would be paid per chunk and would return VBR frames that cannot be appended (D5, D15).

*The pipeline only falls back.* A job renders sentences exactly as before. On the first `ErrNoVoice` for a
sentence, with a chapter entry configured, it renders that chapter whole in one request and stores it; a
chapter already recorded whole is skipped rather than asked for twice; and a chapter that can be joined from
segments is still preferred, because that path is free and precise.

*A rendition is a row, not segments.* Migration 0004 adds `renditions`, one row per chapter per voice, its id
the hash of the audio so the URL is content-addressed like every other file, and its timing stored in the same
`[start, end, start_ms, end_ms, chunk, index]` shape the timeline already sends. It is served from
`/audio/rendition/{id}`. The narration counts treat a chapter with a rendition as complete and add its length
once, not once per sentence. It is deliberately not an assembly: an assembly is a cache that may be deleted,
and this file cost money.

*Two bounds that are not a chunk's.* A chapter request has its own deadline, ten minutes rather than a chunk's
ninety seconds, because a chapter can be minutes of synthesis and cutting it off after it was sent is a charge
with nothing to show for it. And an answer that arrived, was billed and cannot be read is a rejection: the job
fails once with the reason instead of buying the same chapter up to eight times.

*Parts.* A chapter past the provider's reach (D15) is requested in parts of at most nine and a half thousand
characters. Each part is its own rendition row (`part`, `parts_total`) with its own file, because
nothing VBR can be joined. The timeline carries the parts in order with the word clock continued across them,
so the player switches source at a boundary and the highlight never jumps. A part already recorded under the
same plan is never bought again, so a retry after a failed part pays only for the missing ones, and a set that
is not every part from zero is not a chapter: the timeline, the runner's skip and the narration counts all say
so. A single sentence longer than the whole budget is still refused by the driver's own message, which is the
only honest answer for it.

*What this does not do.* The price of each chapter is not written down per row; the catalogue carries the rate
and the ledger belongs with the vault (S5). Deleting a document cascades its rendition rows and leaves the
files for the vault's sweep, the same way a segment's file is kept after a delete.

**D36 — What a recording cost is written on the recording.** Settled 2026-12-12, superseding the last paragraph
of D35. D35 said the price of each chapter was not written down per row and that the ledger belonged with the
vault; the vault (S5) is not started, the fallback spends silently, and "what did this book cost" cannot wait for
it.

*Stored, not derived.* Migration 0006 adds `cost_micros` to `renditions`, filled in when the row is written. The
rate belongs to the entry that answered, so the chain prices every answer once from that entry's `Capability`
and a driver does not have to know what it charges. A box we own is zero, which is a fact and not a null. A
re-render replaces the part's row and therefore its price: the newer recording is the one that exists.

*Millionths of a dollar.* A chapter is about eighty thousand micros, a book about a million, and these are added
up per chapter, per book and later per month. Integer micros keep that arithmetic exact, and the client decides
how to say it (`$0.08 paid`).

*Where it shows.* `spent_micro_usd` on the document, on each row of the shelf, and on each chapter of the
contents list. Not in the reading pane: the player is the product, and a running total beside the highlight is
noise.

*What this does not do.* It is not a ledger of the account. The provider's own answer (`GET /api/v1/key`) is the
truth for the month, including anything spent outside Glimmer, and a monthly view belongs with that rather than
with a sum of rows. It also does not decide *whether* to spend: that is open in #50.

**D37 — A bookmark is a sentence and a word, and the list learns kinds before it learns notes.** Settled
2026-12-13, in the build of U4. The `bookmarks` table has existed since migration 0001 and nothing read it;
this is what fills it.

*One coordinate space.* A bookmark is `(chunk, word)`, exactly what a reading position stores, by the same
argument D25 makes for every other offset: the canonical text is one string and positions in it are byte
offsets, so a bookmark never gets a second space of its own. The sentence and the word are enough to seek to
it, and the chapter is derived from the sentence rather than stored. The server picks the id, so two taps
cannot collide and a retried request is a new row, not a stolen one.

*A row is a kind, not a table.* The marks list is one component that takes rows each carrying a kind, so the
highlights and notes of S7 add kinds instead of a second list with its own sorting. This slice carries the
bookmark kind alone. `note` is accepted and stored but stays empty: notes belong to annotations, and a
half-built notes editor here would be worse than none.

*What a row can say without inventing.* The sentence comes from the server with the bookmark, so the list shows
what the mark is on without loading a chapter's timeline. The audio clock lives only in a chapter's timeline,
so it is read when the list is first shown: the chapter on screen reuses the player's loaded words, the rest
are read once each, and a chapter whose timings cannot be read keeps its sentence and loses only the clock.
Deleting a bookmark is confirmed; undoing it is adding it again. Deleting a document deletes its bookmarks by
cascade, the way it deletes its position, and never its recordings.

**D38 — Annotations are rows over offsets, and the export is the only door out.** Settled 2026-12-13, in the
build of S7's API (U4b). A highlight is two UTF-8 byte offsets into the one canonical text and an optional note,
the same coordinate space D25 gives every position and D18's rule applied to marks: the text is never edited to
carry one. The server fills `quote` from the text so a client cannot store words the document does not hold;
a reparse keeps the id while the text moves (#42), so a row whose quote no longer matches is returned stale and
exported with a note, never silently misplaced and never dropped. The four mark colors are separate from the
pill color, overlap is allowed, and a document holds at most five thousand.

The Markdown export is the only way out: one document per book, chapters in book order, annotations in text
order, a `glimmer` comment carrying each id, and a quote line escaped so the document's own words cannot become
a heading or a list. There is no sync into the vault and no second store; an Obsidian vault is a file she
imports, not a thing the app writes to. That is deliberate, and it is what S6's bearer-token door can carry
later.

**D39 — A selection is bytes, and a highlight is drawn over the runs.** Settled 2026-12-13, in the build of
U4c. Selecting text and marking it had two choices to make, and both are settled by the one coordinate space.

*Selection to offsets.* Every run the reader draws carries its byte range in the document (`data-o` and
`data-e`), so a browser selection becomes two byte offsets without a second coordinate space. A run that is a
word snaps its endpoint to that word's edges, so a highlight in narrated text is word-aligned and a word span
is never split; a run that is not a word (un-narrated text, the punctuation between words) maps exactly, which
is how the un-narrated part of a chapter keeps its precision. The UTF-16 to UTF-8 conversion is
`indexToByte` beside `byteToIndex` in `web/src/lib/timeline.ts`, the one place the plan allows it. The same
byte range is what the API stores and what the export writes, so a highlight never needs a second position.

*Drawing.* Highlights are laid over the run list at render time: the matching runs are wrapped, tinted at 26
percent and given a 2 px underline in their own color, with a note glyph after the last run. The CSS Custom
Highlight API was not used: it would need a second drawing path for an older iPad, and wrapping needs none. A
word run is never split, so `data-w` still marks the current word and a tap still seeks. Tapping a highlight
opens the edit menu instead of seeking; a selection opens the three-control menu, and `H` and `N` do the same
from the keyboard. A mark is a tint and a line, never the color alone.

*The rest.* The last-used mark color is remembered for the tab in `sessionStorage`, not on the server, because
it is how she is marking right now rather than how her books look; it is separate from the pill color. Overlap
is allowed: the later-starting highlight draws over an earlier one, and the list is ordered by position, then
id. Remove and Delete are confirmed. The marks list is one list with a kind on each row, filtered by All,
Bookmarks, Highlights and Notes, where Notes is the highlights that have one, and the Markdown export is the
only way out.

**D40 — The shelf on a laptop is a grid and a panel, and deleting says what it removes.** Settled 2026-12-13,
in the build of U3, closing D32's gap.

*The grid and the panel.* At 1280 and up the shelf is the board's grid of covers, not the phone's list: the
document being looked at is the selected card, ringed rather than recolored, and the panel beside it is the
detail. The panel reads the selected document's chapters and narration, never every row's, because a chapter
list is a hash of every sentence. The phone and iPad keep the list and the Continue card.

*What the panel can honestly say.* A chapter count and the per-chapter state come from the service. "Audio when
finished" cannot: a duration before the audio exists is a guess, so the line is the recorded length when there
is one ("2 h 12 m of audio so far") and is left out when nothing is recorded. The board's copy is corrected to
match. Re-narrate posts the document's own voice for the chapter on screen. Since D56 it asks for a fresh take,
so the chapter is recorded again rather than reused; the panel's line says so.

*Deleting.* The first request measures and changes nothing: a `409` carries `would_remove` (sentences, words,
bytes), and the dialog spells those numbers out with thousands separators and the singular and zero cases. Only
the confirm button sends `?confirm=1`; Cancel has the initial focus; the recordings stay in the vault and the
dialog says so. The phone and iPad reach the same dialog from a per-row action, which the phone board now draws.
This is the screen D32 said was missing, and the confirmation D32 asked to design once, with the mockup.

**D41 — One player for the tab, and it outlives the reading route.** Settled 2026-12-13, in the build of U5.

*Ownership.* There is one `Player` for the tab, made in `web/src/lib/player.svelte.ts` and imported wherever it
is needed, and it still drives one `<audio>` element, never Web Audio, so the lock screen and the media keys
keep working. The reading route adopts it: arriving at the same document keeps it as it is ("keep"), so
returning shows the word that is playing without a reload or a seek; arriving at another saves the first
document's position, resets the audio and the state, and loads the new one ("replace"). `reset()` is what a
replace uses, because the instance is the tab's player and must stay usable; `destroy()` is the one final
teardown, on the tab closing, and is idempotent. A route change is neither.

*One exception to keep, and it settles #84.* A link that names a chapter (`/read/{id}?chapter=3`) is a request
for that chapter, so `keep` still adopts the player and does not reload, but it moves to the named chapter and
does not start playback: the link asked where to open, not to listen. Without this, arriving from the shelf's
own chapter rows would show the word that is playing and ignore the row that was tapped. An index the document
does not have falls back to the saved position, and the address bar is kept true with `replaceState` as she
moves, so a book's URL always names where she is without a history entry per chapter.

*What the layout draws.* The mini player and the bottom navigation live above the routes, so they outlive every
screen: the mini player on the phone and the iPad when a document is loaded (title, chapter, play/pause, a
thin progress line, and a tap back to the reader), hidden on the reader itself, and the bottom navigation on
phones only (Library, and the current reading when there is one). The laptop keeps the reader's own panel and
draws neither. Both are drawn in `mockups/Library.dc.html` and the still is re-rendered.

*The media session.* The metadata is the book and its chapter, and the play, pause, previous and next sentence
handlers are the player's own; a seek forward or back is fifteen seconds, the transport's own step. Nothing
here touches the chapter-growth rules: the newest recording is still taken up only when the loaded file is
drained or a seek lands past its end (#47, #53), and `audio.ts` and its tests are unchanged.

**D43 — A job belongs to the document, and the player adopts what is running.** Settled 2026-12-14, in the
build of #48.

*Why it changed.* The player used to hold one job, assigned by whatever started it and dropped by a chapter
change or a reload. That made a running narration invisible: after a refresh nothing knew a job existed, so a
book quietly kept recording while the screen said it had stopped, and a whole-book job started from the contents
list had nowhere to show how far it had got. It also made the stop unreliable, because the job it reached was
whichever one the player happened to hold.

*The shape.* A job belongs to the document. `GET /api/v1/documents/{id}/jobs` answers with the ones still to
come, `queued` and `running`, newest first, and the player asks it when a book opens and once a second while
anything is. The list is the truth: the job a control acts on is derived from it (this chapter's, else a
whole-book one, else the newest) rather than assigned, so no second action can take the first one's controls
away. One timer per document, not one per job, and a job that has gone is asked about once so a failure can say
why. A background re-read of the chapter is not an alarm: it retries on the next tick rather than reporting a
failed poll as the box being unreachable.

*Where it shows.* The book tab lists every running job with its own count and a Stop each, because the queue
runs two; the transport says "recording the rest of the book, 40 of 300 sentences" for a job that covers more
than the chapter on screen. Two widths, one component.

*The position.* A chapter she opens is where she is, even before a word plays, so a reload reopens it rather than
wherever the last played word was. A chapter a *link* named does not move her position, which is D41's exception
read the other way: following someone else's link is not settling into a page.

**D51 — The icons are Lucide, bundled at build time, and the boards' hand-drawn glyphs are placeholders.** Settled 2026-12-14, on Autumn's say that the app's icons looked homemade.

*The choice.* Every inline `<svg>` in the app (about 45, copied between 16 components, each with its own path data and stroke) is now a Lucide icon imported one by one from `@lucide/svelte` (ISC licence, a devDependency like the `@fontsource` fonts). Vite tree-shakes them into the embedded build: nothing is fetched at runtime, so the rule in `docs/STANDARDS.md` §5 (no third-party icon at runtime, bundled or absent) holds, and `scripts/check-no-external.mjs` still passes. The cost is about 12 KB on the uncompressed build.

*The map.* close X; selected Check; back ChevronLeft; shelf and Library Library; Reading BookOpenText; Settings Settings; search Search; add Plus; row menu Ellipsis; play and pause Play and Pause; skip RotateCcw and RotateCw with a 15 set over them; bookmark Bookmark; note MessageSquare; highlight Highlighter; copy Copy; save Download; remove Trash2; contents TextAlignStart; focus Focus.

*What stayed.* The skip number is a text span over the icon, because Lucide has no turn arrow with a number in it. The cover and the `Aa` button are type, not icons. Sizes and stroke widths are still set per place by CSS, so the 44 px targets are untouched.

*The boards.* `mockups/*.dc.html` still draw the old glyphs. They are exported canvases, and redrawing 40 of them by hand would fake a fidelity the build does not need; `mockups/README.md` says so, and names Lucide as the icon set the boards stand for. The next time a board is re-exported it should use Lucide's own paths.

**D50 — Search inside a book is a derived index over the sentences, and it cannot go stale.** Settled 2026-12-14, in the build of #70's server half.

*The choice.* FTS5, as #70 asked, over the `chunks` table: an external-content virtual table (`chunks_fts`, migration 0011) that stores no text of its own, kept by triggers on insert, update and delete of the sentences it describes. FTS5 is in the `modernc.org/sqlite` build with `CGO_ENABLED=0`; a store test fails with that sentence if it is ever not. The unit is the sentence because that is what a position, a bookmark and a link already address (D25, D37, D46), so a hit opens the way they do and there is no second coordinate space.

*Why it cannot go stale.* A reparse (D48) deletes and re-inserts a document's sentences in one transaction and the triggers rebuild the index in it, so nothing can find text that is gone or point at an old offset; a delete cascades the same way. A hit is read back from the live `chunks` row, never from the index. Books already on the shelf are indexed once, by the migration.

*What a query is.* Words. Each word is quoted before it reaches FTS5 and a phrase in double quotes is kept whole, so `NOT`, a stray quote or a hyphen is never syntax and never a 500. All words must be present, the last bare one is a prefix so results follow the typing, case and accents fold, and a query is bounded (200 characters, 12 words or phrases, 50 hits) and one over a bound is refused with a 400, never shortened, because a shortened query would return sentences that lack a word that was typed. The `word` of a hit is worked out from the same parse as the query, so it is the first word that is the first thing typed, whole for an earlier term and a prefix only for the last. Results come in document order, not by rank: in a book she is looking for where, not which is best.

*Not done.* The reader has no search box yet: it needs a mockup first (D26) and a place in the reading pane, and that is the next slice. Semantic search over embeddings is a later decision, because embedding a book sends its text off the box (it would be hers to start, per document, like #40).

**D49 — A document knows its author, from the file and nothing else.** Settled 2026-12-14, in the build of #87's offline half.

*The choice.* An epub's package file names its creator and the parser already read it, then threw it away. It is now `docs.author` (migration 0010), carried by `FromDoc`, listed and returned by the API, and drawn as the line under a title on the shelf, which is where `mockups/Library.dc.html` already puts it; the search box finds an author as it finds a title. It is catalogue data on the row, never part of the text, the hash or an offset.

*What it is not.* No network and no new outbound host: this is not the Open Library idea in #87, which stays its own decision. No cover image either: the drawn cover stays, and an image from the file would need a bounded, sniffed, same-origin endpoint of its own. A paste, a link and a book that names nobody have an empty author and the row shows nothing rather than a guess.

*Books already on the shelf.* They have no author until they are read again: a reparse (D48) takes the new parse's author, and one that finds none leaves what the row had.

**D48 — A reparse is an explicit replace, and the words decide where her marks go.** Settled 2026-12-14, in the build of #42's second half.

*The choice.* `POST /api/v1/documents/{id}/reparse` reads the file D47 kept with the parser as it is today and replaces the chapters and sentences of the same row, in one transaction. It is not a new document, so D11 stands: the id stays, and it is the hash of the old text, not the new, while the row stores the new text's hash. Chapter and sentence ids are built from the row's id (`FromDocAs`) so nothing that points at them moves. The title, source kind, creation date and saved file stay; the title changes only if it was empty.

*Her marks.* Everything of hers that hung on a sentence is read before the old sentences go and written back after the new ones exist, by the words and never by the old offsets, because a parser fix can move every offset. A place or bookmark looks for its whole sentence (nearest occurrence wins when a sentence repeats), then for the first word at or after it that survives with the few words after it, then falls back to the start of the chapter with the same title. The answer says `kept`, `moved` or `chapter`, and a `chapter` fallback is told to her in a sentence. A highlight is found by its quote, nearest first; one whose words are gone keeps its old offsets and reads as stale, which `annotations` already does on every read. Nothing is dropped.

*Audio.* Segments are keyed by text and voice, so a sentence the new parse shares with the old one costs nothing to narrate again; a changed sentence costs one recording. A paid whole-chapter rendition does not carry over, because it hangs on the chapter row and its timings name sentences that may have moved. What it cost does (D36): before the chapters go, each chapter's bill is written to `retired_spend` (migration 0009), which `SpentBy` and `SpentByChapter` add to the live renditions, so a reparse, even one that changes nothing, never resets what a book cost. The audio files stay in the vault, as they do for a deleted document.

*The id is not the hash any more.* After a reparse the row keeps `hash(old text)[:16]` while it stores the new text's hash, so the old text uploaded again is a new document whose id is taken. `AddDocument` gives it the old id plus the first eight characters of its own hash, rekeying its chapters and sentences, rather than overwrite the first document's saved file and then fail on the key.

*What stops it.* No saved file is a `409` that says to upload the file again; a text-only re-chunk could not recover an epub's chapters, so there is none. A queued or running recording is a `409`, because the sentences it is for are about to change. A new text equal to another document's is a `409`. Without `?confirm=1` it only parses and reports what would change, as delete does.

*Judge call: no snapshot.* The runbook asks for a snapshot first. The replace is one transaction, so a failure of any kind leaves the old document whole, and a test pins that; a `VACUUM INTO` of the whole library before each reparse would add seconds and a second copy of every book for a guarantee the transaction already gives. The nightly snapshot is still the answer to "the parser was wrong and I want the old text".

**D47 — What she uploaded is kept, and it is hers, not a cache.** Settled 2026-12-14, in the build of #42's first half.

*The choice.* A reparse needs the original bytes, and the text in the database is already a reading of them. So an
upload is saved as `data/sources/<doc-id>`, one file per document, mode `0600` in a `0700` directory, and the
document row's `source_ref` says `sources/<doc-id>`. It is not under `data/audio/`: audio may be deleted and rebuilt,
this may not, because nothing can rebuild a file she chose.

*What is kept.* A file upload keeps its own bytes, byte for byte, bounded by the 25 MiB upload cap (the store
refuses a larger one, and a test pins the two numbers together). A paste has no source. A link keeps the page that was
fetched, not the address, so a reparse never goes back to the network; the content type is not kept, which slice 5
must guess from the bytes.

*The lifecycle.* The file is written inside the add transaction after the duplicate check and before the insert, and
removed if the insert does not commit, so a failed add leaves nothing behind. A duplicate keeps the first source; a
second upload of the same text does not replace it. Delete moves the file aside inside the row's delete transaction and removes it after the commit, so a re-add of the same text cannot lose its own file; a file
already gone is fine, and one that cannot be removed is a warning, not a failed delete, because the document is
already gone.

*Not done here.* No endpoint reads it yet: the verb is the next slice. The nightly backup does not copy
`data/sources/`, and `docs/BACKUP.md` says so; whether other people's books should leave the box is the owner's call.

**D46 — A link lands on a sentence, and the sentence is a chunk and a word.** Settled 2026-12-14, in the build of #92.

*The choice.* The question was a chunk and a word, or a byte offset. The reader's URL carries the chunk and the
word: `/read/{id}?chapter=3&chunk=146&word=2`, and `?chunk=146` alone is the start of that sentence. It is what a
saved position and a bookmark already store (D25), so a bookmark's own link needs no conversion. A highlight is
named by the sentence its first word is in, which the reader can say from the chapter's words, so a byte offset is
not accepted: it would be a second way to say the same thing, with its own parser. One parser (`placeFrom`, beside
`chapterFrom`) and one rule.

*What it does.* The book opens on that chapter and puts that word under her, paused, and the same when the tab already holds the book (a link followed from the mini player). A place carries no chapter of its own, so it is looked for in the chapter that opens: the one `chapter` names, else her saved one. The address bar always writes both for a book with chapters, and a hand-written `?chunk=` on its own lands only when the sentence is in her saved chapter; finding the chapter from a chunk would cost a request for every book's chunk counts, and is not worth it for a link nobody generates. It is D41's exception again:
a link says where to open and never starts playback, and the place a link names is not a place she has settled in,
so it is not written as her position until she plays or seeks there. A chunk the chapter does not have, one that
is not recorded yet, a word past the end of its sentence or junk is not a place: the chapter opens and the saved
position is left alone, which is what a stale link should do.

*The address bar.* It names where she is by `replaceState`: the chapter on screen and the sentence the current
word is in (a one-chapter document names only the sentence). It changes with the sentence, not the word, so it
moves a few times a minute. The address is read from the browser and not from `page.url`, which `replaceState`
leaves behind: a guard that read `page.url` never saw its own write, so a book opened without a `?chapter=`
rewrote its address forever and froze the tab.

*What it fixes on the way.* Opening a chapter by a link, and any open that fell back to the chapter's first word,
used to save that first word as her position when she left, which was the very thing D41's exception forbids.
The word an audio load puts under her after a link is now held as the link's, not hers.

*Not done.* A bookmark row that copies its own link. Rows are one button, a copy control inside would be a second
control in a button or a restructure of the row, and the board would change with it; the address bar is the link
to copy for now.

**D45 — A start does not burn an attempt, and the chain is where that is decided.** Settled 2026-12-14, in the
build of #57.

*Why it changed.* A container that has just started can fail its first probes because its networking is not up,
with nothing wrong with the box or the provider. All three entries failed inside four seconds, the job went back
to the queue with `attempts` at 3, and a few updates spread over a long book could fail it for good without one
real error.

*The choice.* Of the issue's two shapes, a grace period in the chain, not a service that stops counting. The chain
is the only place that knows *why* nothing answered: a probe that could not connect is a request that sent and
billed nothing. The service only sees "no voice", and teaching it to forgive some of those would also forgive the
real ones. So the service is unchanged, `attempts` still counts every claim, and the eighth attempt still fails a
job (a test pins that).

*The shape.* `Options.StartGrace` is a window after the chain is built, 30 seconds in the server and none by
default. Inside it a probe that fails is logged and not counted against the breaker, and a pass over the chain
that found nobody only because of such probes is repeated after two seconds instead of being returned. So the
run waits out the start-up and the job never sees it. Only probes are forgiven: a render that fails was sent
somewhere, and counts as before. Past the window the first pass is the only one, exactly as before. A stop or a
shutdown ends the wait at once.

*What it costs.* A box that is truly down at start delays a run by up to the grace, once per process, before the
paid fallback is considered for that sentence. That is the price of not mistaking a start-up for an outage.

**D44 — The shelf reports what is happening, not only what has happened.** Settled 2026-12-14, in the build of the
second half of #48.

*Why it changed.* A book being narrated said "Part narrated, 62%" on the shelf, which is stored narration and not
what is going on. D43 made a running job visible in the player; the shelf was still blind to it.

*The shape.* `GET /api/v1/jobs` answers every job still to come across the library, newest first, in the shape the
document-scoped list already has. The status line is a function of the stored narration *and* the book's active
job: "Narrating, N%" while one runs, "Waiting to narrate" while one is queued, and the stored wording otherwise.
N is the job's own count, never a guess, and never 100 while it runs. A job counts for its book whatever the
filter hides.

*Polling.* One request for the whole shelf, every five seconds, only while any book is recording, and none when
nothing is. A narration started from the shelf's own panel asks at once, so the first job arms the timer; one started
on another device while the shelf is open and quiet is seen the next time the shelf loads. A failed ask leaves what was shown. When a book that was recording is no longer, the shelf reads its
counts again.

**D42 — The app asks for an update, and never performs one.** Settled 2026-12-13, in the build of U6, which is
the app's half of D20.

*What the app may do.* It writes one of two files into the folder `GLIMMER_SIGNAL_DIR` names: `check` (look up
the newest digest) or `requested` containing the single word `latest` (move to it), always to a temporary name
and then a rename, and only after the screen has asked. It reads the three files the host watcher leaves:
`available.json`, `result` and `heartbeat`. It never calls GHCR, never touches Docker, never changes what the
box runs, and never writes anything else into the folder. The container stays read-only; `./update-signal` is
the one writable mount, added in the same commit that first reads the variable.

*The endpoints.* `GET /api/v1/system` reports the build stamp and whether the folder is configured;
`GET /api/v1/system/update` reports the parsed answer, the last result, whether a request is waiting, and the
watcher as `alive` or `silent`, where silent means the heartbeat is older than thirty minutes because the tick
is every ten. `POST .../check` and `POST .../apply` answer `202`, `409` while a request waits, and `503` with
what to do when the folder is missing or unset. Control characters are stripped from anything read from those
files before it becomes JSON, because one raw tab made `result` invalid on the real box once (AGENTS.md).

*The screen.* Settings shows the build, the update state and the two buttons, the voice chain with each entry's
state and cost and never a machine name, and the library's look through the Appearance sheet. The phone's
bottom navigation gains Settings now that the screen exists. `mockups/Settings.dc.html` is the board, and the
Library board's navigation gains the third item, both stills re-rendered.

*Deploying is still the operator's.* Merging this does not update the potato. Its compose file has to gain the
`update-signal` mount, so the box needs a `git pull` in `~/Glimmer` before its next update; the watcher changes
the image and not the compose file, and that pull is Autumn's step.

**D52 — The app is Glimmer; Vesper was the working name.** Settled 2026-12-13 (#80). The rename happens once,
repo-side first and then on the box: the module path, binary, `GLIMMER_*` variables, image, units, database
file, the voice box package and the docs all change together, while past commits and `docs/handoffs/` keep the
old name as the record. Two things cannot rename and are replaced instead: the GHCR package starts empty, and
the R2 bucket is copied to a new one and the old one left read-only for a release before it is deleted. The
port is not a name and stays 8900.

**D53 — The shell is precached by a service worker that caches nothing else.** Settled 2026-12-15 (#113), under
homelab rule 2.16. An installed launch fetched the shell, JS and fonts over Tailscale before anything painted.
The worker precaches one build's own files (`$app/manifest`'s `immutable` and `assets`) plus the `/` fallback
shell into a cache named for `$app/env`'s build version. A navigation is answered from the cached shell and a
precached path from the cache; `/api/*`, `/healthz`, `/audio/*`, a range request, a write and everything else
not in the list go to the network untouched, and the worker never writes a response back into a cache. A new
build's cache name is new, and activation drops the old shells; `skipWaiting()` lets the release replace the
cache on the next load instead of waiting for every tab to close. The app registers the worker itself because
`ssr = false` means Kit's injected registration never reaches the static fallback. The shell cache headers
from trap 23 stay as they are; `src/lib/shell.test.ts` pins the precache list, the versioning and every
refusal.

**D54 — A voice an entry does not have cached is that entry's limit, not the request's.** Settled 2026-12-15,
in the repair of the paid path. D24 stopped the whole chain when an entry refused a request, because the next
entry would refuse it too. That is true for an empty input or an unsupported format, and false for a voice:
each box caches its own set, and OpenRouter offers fifty-odd voices, so a box can say 404 for a voice the
other box or the paid entry can speak. A 404 from a box is now `ErrUnavailable`: the entry is counted
healthy, the chain says why and moves on, and a voice no box has cached leaves the chapter to the paid entry.
A 400 or 422 is still the request's fault and still ends the chain at once. If no entry is left to try, the
pass ends as `ErrNoVoice`, so the existing retry and chapter-fallback paths apply unchanged.

**D55 — An explicit paid route is the chapter entry from the start, stored with the job.** Settled 2026-12-15,
in the build of the explicit switch. Auto fallthrough stays as D35 describes: the boxes are tried first and the
paid entry answers when they cannot. On top of that, a narration request may say `route: paid`, which skips the
sentence boxes and renders every chapter that is not already recorded whole through the chapter entry, even
while a box is awake. The route is stored in the job's spec (`route: paid`; auto is omitted so an old job row is
the same spec) so a retry stays on it and a repeated request finds the same job. A `paid` request is refused
with a `400` when the chain has no chapter entry, because queueing it to fail would be a lie. A chapter already
finished from free segments is not bought again; re-recording what is already there is a re-narrate (#4), not
this. The Book panel offers the switch when `GET /api/v1/system` says `paid_voice`, and asks before it spends:
one chapter in one request, about $0.05 per audio hour.

**D56 — A re-narrate is a fresh take, and the old take stays in the vault.** Settled 2026-12-15 (#4, Autumn's
choice from the three shapes). Content addressing makes a narration request for an already-recorded chapter
finish at once; that made Re-narrate a lie. A re-narrate now records the named chapter again in the current
model and voice. The segment spec gains a take number (`take` is omitted at 0, so every segment made before
takes existed keeps its spec and id), and `chapter_takes` names the current take spec for a chapter, model and
voice. While the job runs the old take keeps playing; the take is committed only after the whole chapter is
recorded, so a failure, stop or crash leaves the old audio in place with the finished pieces of the new take in
the vault for the retry. Old takes are never deleted (D9). A fresh request names one chapter, because the
commit is one chapter's; whole-book catch-up still fills gaps rather than replacing. A rendition's id covers
audio and spec so the same bytes in a second take are their own row. The player does not treat a fresh job
as a voice switch while it runs (the old timeline would satisfy the switch and hide the new take); it notices
the fresh job finishing and takes over the new take at the current word then, the way a new voice does. The
take is for the voice it was recorded in: if she chooses another voice before it finishes, that switch wins
and the committed take is there when that voice is asked for again.

**D57 — A consumer comes before the vault.** Settled 2026-12-19. S6 moves ahead of S5. The earlier ordering
put the vault first because handing out audio that might be lost was worse than no consumer; that is no
longer the call. Glimmer's audio can be regenerated and a blackout before S5 is accepted. Embedding the
read-along into real host readers (Harbor, the new notebook app, Polaris) is what sizes the API and the
embedding boundary, so that work goes first; the vault follows when a consumer has exercised the surface.
The S4 failover drill and catalogue editor are parked, and release/polish waits until there is something
worth releasing.

**D58 — Embeds are headless; the host owns the reader.** Settled 2026-12-19 on the goal. In every host app the reader
keeps its own look and controls, highlights and annotations; Glimmer adds audio and the moving word
highlight and gets out of the way. No iframe or link-out is the primary surface, and no Glimmer chrome
(voice picker, engine state, transport settings) is shown inside a host. Turning the integration off
leaves the host's ordinary reader unchanged. Glimmer's `/api/v1` is the integration surface: the host
submits its text (or link/file) to get a document id, asks for narration when wanted, reads the timeline's
word offsets and timings, and plays the audio. Each app keeps its own SQLite database and stores a small
link row from its local item to the Glimmer document id; there is no shared database. Glimmer's text-hash
idempotency and content-addressed audio are the shared memory: the same text submitted by another app
resolves to the same document and narration. The client that maps timings to the host's rendered DOM and
paints the highlight is still to be designed and packaged; the bearer-token door for service consumers is
part of S6.

**D59 — The consumer door, and Harbor's contract.** Settled 2026-12-19 (Autumn's answers) and built in the
first S6 slice. The second door reads `GLIMMER_TOKEN_<CONSUMER>` from the environment: the value is a
plaintext token the operator writes in `~/Glimmer/.env`, hashed with SHA-256 when the handler is built so
only the hashes are kept, and compared in constant time. The lowercased suffix is the consumer's name and
is what the logs show; no code path logs or returns a token. A blank line is not a token, and revoking is
one command: blank it and recreate the container. `/healthz` stays exempt from both doors, the player's
`Tailscale-User-Login` door is unchanged, and a request carrying `Authorization` is judged by that header
alone so a broken token fails loudly instead of silently falling back to the browser door.

Harbor is the first host (`~/Documents/Projects/Harbor`, Go + SQLite + SvelteKit). It sends its normalised
`reader.text` as plain text to `POST /api/v1/documents`, which becomes Glimmer's canonical text. Harbor
keeps a link row (`item_id` -> Glimmer document id, text hash, updated_at) in its own SQLite, and its
backend proxies timeline and audio with `GLIMMER_TOKEN_HARBOR` so the browser talks only to Harbor.
Glimmer's UTF-8 byte word offsets are converted to code points and painted through Harbor's existing DOM
source map as a host-styled highlight overlay over the moving word while listening, without rewriting
Harbor's DOM; Harbor's own highlights stay untouched, and turning the integration off removes the overlay
and audio and restores the exact reader. No Glimmer voice or engine chrome is shown. Auto fallthrough
across the chain, paid entry included, is acceptable for headless consumers, and the intake text is the
host's choice. The notebook app (likely the same Go + SQLite + SvelteKit shape on the tailnet, desktop
sync later) and Polaris follow once Harbor proves the contract; how the read-along client is packaged is
still open.

**D60 — The read-along client is a shared package, pinned by commit.** Settled 2026-12-19 (Autumn's
choice). The browser-side parts Harbor proved are one package, `@autumnsgrove/readalong`, in this
repository at `packages/readalong`, installed by each host as a pnpm git dependency on that
subdirectory at a pinned commit (`github:AutumnsGrove/Glimmer#<commit>&path:/packages/readalong`). It
ships plain ESM JavaScript with `index.d.ts` types, no dependencies and no build step, so a host
needs no registry and the lockfile records the exact commit. It owns the clock math (word lookup,
part offsets, elapsed time, `formatClock`), the audio controller (one or more parts on one clock,
play/pause/stop/end/error and the active-word callback) and the moving-word overlay boxes
(`boxesForRange`, `fillWordBoxes` into a host-owned layer). It deliberately does not own the host's
reader, its text normalisation, its DOM source map, its listen HTTP routes, narration polling or any
UI chrome: the host hands it code-point word spans and a DOM Range, and styles the overlay itself.
Glimmer's UTF-8 byte offsets are converted to code points by the host's server before they reach the
browser (Harbor's `listenReady` is the worked example), and the browser never sees Glimmer's address
or token. Harbor is the first consumer and its reader switches to the package; Polaris and the
notebook app follow. A contract change is a package commit plus a host-side pin bump, never two
implementations drifting apart.

**D61 — The container door is a second loopback listener, bearer-only.** Settled 2026-12-20 from pi-review's
finding on the bridge (#126). A container on Harbor's network cannot reach the host's loopback, and the app
must not bind a non-loopback address to meet it. The app therefore opens a second loopback listener,
`127.0.0.1:8901`, which accepts service bearer tokens only and refuses `Tailscale-User-Login` outright: the
tailnet listener's trust in that header comes from only `tailscale serve` being able to reach it, and a host
bridge forwarding from a container network would let a container forge it. The host bridge
(`deploy/bridge/glimmer-bridge.socket`) binds Harbor's Docker gateway address and forwards to 8901, so the app
stays loopback-only while the bridge owns the one network-facing socket. The bridge carries no dependency
that dies on a Docker restart (`FreeBind` waits for the bridge to exist).

**D62 — The chrome is tinted by the book.** Settled 2026-12-21, Autumn's pick of three directions drawn in
`mockups/directions/` (A Night Shelf, B Reading Room, C Tinted by Book); the boards for C, `C-tinted-by-book.html`
and `C-complete.html`, are the spec for every screen outside the reading pane. The reading pane, transport,
word highlight, bookmarks and annotations are not redrawn. The room is a neutral violet-navy with four surface
steps and a top-edge highlight, still dark only; the colour comes from the document in focus.
- **Colour has two jobs.** The highlight colour (`--pill`, a setting) is the voice: Resume, progress, the
  current chapter and a book that is narrating, and nothing else. Chalk is every other primary action. A
  book's hue (`coverHue`) tints its cover, the Continue card, its own sheet and the mini player. That tint steps
  to 40 degrees past the pill hue when it lands within 40 degrees of it, so the highlight colour stays visibly a
  different thing from the card; legibility was never at risk, since the button is far lighter than any tint
  (C18). A Chalk pill is neutral and needs no step.
- **Origin is its own field.** `source` already means how a document arrived (paste, link, file, epub), so the
  app that sent a document is `origin`: the bearer consumer name for documents that come through the API, empty
  for ones added in Glimmer. The shelf opens on Mine (empty origin); Harbor, Ink and Polaris are views of their
  own, each with a tint and a glyph, and an article is a tile where a book has a cover. An app's chip appears
  only when the library holds one of its documents, with a neutral glyph and tint for any app beyond the known
  three; Mine and All are always present (settled 2026-12-21). Status (reading, finished, narrated, not
  narrated) is a separate filter, so the old Pasted filter goes. `origin` ships first, in its own pull request,
  before any of the screens that use it.
- **The shell is stable.** Library, Reading and Settings are always present and Reading opens the last
  document; the phone's bar is a floating island with the mini player above it in the playing book's colour.
  Settings has no back arrow and no "Go to the library" button, except on the iPad, whose shell has neither
  island nor rail and so keeps one back arrow in the Settings header.
- **Type and copy.** Asimovian is the wordmark only, titles are Atkinson, the interface is Lexend, and no new
  font is added. A voice box is labelled only when it is asleep. Every sheet has one anatomy: a grabber, a title
  row with Close, a body and a footer pinned to the thumb, and a confirmation names the document first.
- **Build order.** `origin`, then tokens and the shell, the shelf, settings, and the sheets, one pull request
  each, each changing its boards in the same PR (D26). A and B stay on the shelf of `mockups/directions/` as the
  record of what was not chosen.

**D63 — The app fetches a cold recording from R2 over the S3 API, with its own read-only token.** Settled
2026-12-22, the first piece of S5. A recording the database points at and the working set has evicted is a cache
miss (AGENTS.md), and the first answer to a miss is the vault, never a second synthesis.

- **A second, read-only credential, in the app's own environment.** D22 kept the backup's rclone keys on the
  host; the app gets its own read-only view of `glimmer-backups` minted with `cf` (docs/BACKUP.md §2), set as
  `GLIMMER_VAULT_URL` (the S3 endpoint), `GLIMMER_VAULT_KEY_ID` and `GLIMMER_VAULT_SECRET`, with
  `GLIMMER_VAULT_BUCKET` optional and defaulting to the backup bucket. All three set turns the fetch on; all
  three blank leaves it off, which is the normal state; half a set is a warning and the fetch stays off, so a
  typo cannot stop the library from opening. The values are never logged or echoed in an error, and `doctor`
  reports the trio as one line by asking `vault.FromEnv` the same question the binary does (`vault present`,
  `vault off`, or `vault misconfigured` for half a trio or a URL that is not https).
- **A bodyless signed GET, signed by hand.** SigV4 in the standard library rather than an S3 SDK: the only
  request the app ever makes is one GET of one object by key (`audio/<xx>/<hash>.mp3` for a segment,
  `audio/renditions/<hash>.mp3` for a paid take), signed with the host, `x-amz-date` and the empty-body hash,
  region `auto`, service `s3`. The signer reproduces AWS's published S3 GET Object signature; the test pins a
  synthetic vector computed independently so no AWS-shaped key id sits in the repository.
- **Where a miss is noticed.** Two places: joining a chapter from segments (`internal/narrate.join`, when a
  segment file is not on disk) and serving any audio URL (`OpenAudio`, which covers a missing paid take as well
  as a segment). An assembly under `data/assemblies/` is never fetched: the bucket never held one, and the next
  timeline request rebuilds it from its segments.
- **Bounded, atomic, and honest when it fails.** One fetch is bounded at 20 s, lands in a temp file beside its
  destination and is renamed into place, so a half-written download never looks like a recording; a temp a
  killed process left behind is swept at startup before any listener opens (`SweepTemps`), the audio tree as
  well as the assemblies cache, because the nightly backup copies the audio tree and would otherwise upload it
  to the vault for ever. A 404 is reported as
  the same missing recording the box reported before; a timeout, a 403 or a 5xx is the same 503 to the client
  with the reason in the log and none of it in the response. The fetch never triggers a synthesis.
- **Not in this decision.** The working-set cap (evict by `last_played_at`, 8 GiB, never the open document) is
  still to build, and should only evict what the vault can answer for.

**D64 — The notebook export: one markdown note per document, and a push to Inky Letters' ingest door.**
Settled 2026-12-29 (ink D121, qa round 50). The library's way out is `glimmer export`.

- **One renderer, two destinations.** `internal/notebook` is pure: `Notes` turns each document into
  `Literature/Glimmer/<slug>.md` in the shared EXPORT.md shape (frontmatter in the fixed key order with
  `glimmer_author` last; one managed `highlights` section with quotes, notes and `hl` comments; `stale=true`
  on a moved mark). `glimmer export -out DIR` writes those files and `manifest.json` to a new or empty
  directory (staged beside it, renamed into place when complete); `glimmer export -push` sends the same note
  to the notebook's `POST /api/ingest` with `GLIMMER_INGEST_TOKEN`. Colliding titles append the document's
  short id; the id is the identity.
- **The token lives in `~/Glimmer/.env`, never in the notebook's.** Minted on the box with
  `ink ingest-token mint glimmer`; the notebook stores only its SHA-256. `GLIMMER_INGEST_URL` defaults to
  `http://127.0.0.1:8902` (host network). Neither value is logged or put in an error; `doctor` reports them
  as present/missing only.
- **A conflict fails that item and leaves the note alone.** A `409` from the notebook (she edited the marked
  section since the last send) is printed with its short reason and makes the run exit non-zero; a `401`
  stops the run; every other item continues. Re-running is idempotent: unchanged sections come back
  `unchanged`.
