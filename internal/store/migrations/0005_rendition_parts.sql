-- Migration 0005: a chapter recorded whole may arrive in parts (D15, D35).
--
-- The paid fallback's model reads about three thousand words at a time and its buffered answer is capped, so
-- a long chapter is requested in parts and each part is its own file: what it returns is VBR and cannot be
-- joined. `part` orders them and `parts_total` is what makes a retry after a failure cheap — a part already
-- recorded under the same plan is not bought again.
--
-- SQLite cannot drop a constraint, so the unique key changes by rebuilding the table. The rows carried over
-- are single-part recordings, which is exactly what part 0 of 1 means.
CREATE TABLE renditions_next (
    id          TEXT    PRIMARY KEY,
    chapter_id  TEXT    NOT NULL REFERENCES chapters (id) ON DELETE CASCADE,
    spec_json   TEXT    NOT NULL,
    part        INTEGER NOT NULL DEFAULT 0 CHECK (part >= 0),
    parts_total INTEGER NOT NULL DEFAULT 1 CHECK (parts_total >= 1),
    audio_path  TEXT    NOT NULL,
    bytes       INTEGER NOT NULL DEFAULT 0 CHECK (bytes >= 0),
    duration_ms INTEGER NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    sample_rate INTEGER NOT NULL DEFAULT 0,
    channels    INTEGER NOT NULL DEFAULT 0,
    timing_json TEXT    NOT NULL DEFAULT '',
    timing_kind TEXT    NOT NULL DEFAULT 'none',
    engine      TEXT    NOT NULL DEFAULT '',
    model       TEXT    NOT NULL DEFAULT '',
    voice       TEXT    NOT NULL DEFAULT '',
    created_at  TEXT    NOT NULL,
    UNIQUE (chapter_id, spec_json, part)
) STRICT;

INSERT INTO renditions_next (id, chapter_id, spec_json, part, parts_total, audio_path, bytes, duration_ms,
                             sample_rate, channels, timing_json, timing_kind, engine, model, voice, created_at)
SELECT id, chapter_id, spec_json, 0, 1, audio_path, bytes, duration_ms,
       sample_rate, channels, timing_json, timing_kind, engine, model, voice, created_at
FROM renditions;

DROP TABLE renditions;
ALTER TABLE renditions_next RENAME TO renditions;
CREATE INDEX renditions_chapter ON renditions (chapter_id);
