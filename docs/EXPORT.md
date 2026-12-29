# Export to the notebook

Glimmer's half of the notebook's shared markdown shape (ink `docs/EXPORT.md`, ink D121, D64): one note per
document under `Literature/Glimmer/`, the same file whether it is written to a folder or sent to the
notebook's ingest door.

## Commands

```bash
glimmer export -out ./glimmer-export                 # standalone files + manifest.json, no network
glimmer export -out ./glimmer-export -push           # and send each note to the notebook
glimmer export -push                                 # send only
glimmer export -push -ingest https://host:8902       # a notebook somewhere else (default GLIMMER_INGEST_URL or http://127.0.0.1:8902)
```

- `-out DIR` writes a new copy only: `DIR` must not exist or must be empty. Everything is staged beside it
  and renamed into place when complete, with `manifest.json` listing every file's bytes and SHA-256. The
  export is deterministic: two exports of unchanged data are byte-identical except `exported_at`.
- `-push` reads `GLIMMER_INGEST_TOKEN` (the token minted for glimmer in the notebook,
  `ink ingest-token mint glimmer`) and sends each note to `POST /api/ingest`. It prints one line per note
  (`created`, `updated`, `unchanged`, or `failed` with the notebook's short reason, e.g.
  `conflict: section_changed`) and exits non-zero when any note failed. A `409 conflict` means she edited the
  marked region in the notebook since the last send; the notebook left her words untouched, and nothing is
  resent until the item changes. A `401` means the token is wrong or revoked: the rest of the run stops.
- On the potato the container is `read_only`, so run it with a writable destination:

  ```bash
  cd ~/Glimmer
  docker compose run --rm --no-deps --entrypoint /app/glimmer glimmer export -data /data -push
  ```

## One note per document

**Path:** `Literature/Glimmer/<slug>.md` — the title lowercased, runs outside `a-z0-9` collapsed to `-`,
trimmed, at most 80 characters (`untitled` when nothing is left). Two titles that collide (case-insensitively)
append `-<short id>`, the first eight characters of the document id.

**Frontmatter**, in the notebook's fixed key order, strings double-quoted:

```yaml
---
title: "The Hobbit"
aliases: []
created: "2026-11-18T18:00:00Z"
updated: "2026-11-20T18:00:00Z"
tags: []
source_app: "glimmer"
source_id: "0123456789abcdef"
kind: "epub"
deleted: false
export_version: 1
glimmer_author: "J. R. R. Tolkien"
---
```

`created` is the document's saved time, `updated` is its newest annotation (or `created` with none);
`glimmer_author` is written only when the document has an author. There is no `source_url`: Glimmer keeps
the fetched page, not the address it came from (D38, #42), so it has none to write.

**Body:** one managed section, `highlights`, holding every annotation in text order under its chapter
heading (`### Chapter`, or `### Chapter N` when the chapter has no title):

```markdown
<!-- app:glimmer section=highlights -->
### First

> One. Two.
<!-- hl id=a0000000000001 color=sky -->

Her note on the quote, as the paragraph after it.

> \- a hyphen line.
<!-- hl id=a0000000000002 color=rose stale=true -->

<!-- /app -->
```

A stale mark (the text moved under its offsets after a reparse) keeps its place with `stale=true`, never
dropped. A document with no annotations has no section. A line in her note that begins an HTML comment
(`<!-- /app -->`, `<!-- app:… section=… -->`, `<!-- hl … -->`) has its `<` written as `&lt;`, so her words
render the same and can never add a marker, break the managed block or forge a highlight comment.

## How a re-send behaves in the notebook

The notebook replaces only the `highlights` section's content on a re-send; anything she wrote outside the
markers and any frontmatter key it does not own stay as they are. If she edited inside the section since the
last send, the notebook answers `409 conflict` and writes nothing. Glimmer's payload for each note is
`{path, title, body, metadata}`: `body` is the marked section above, and `metadata` carries the frontmatter
keys above except `title` (which is the payload's `title`).
