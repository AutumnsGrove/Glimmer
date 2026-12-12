-- Migration 0004: whole-chapter renditions, for the paid fallback (D15, D35).
--
-- A voice box is asked for a sentence and the chapter file is joined from appendable frames (D5). The paid
-- fallback can only be asked for a chapter, and what it returns is one VBR stream, so its result is stored
-- whole here instead of as segments. That is why this table exists at all: a segment is a sentence, and a
-- chapter-sized recording is not a sentence.
--
-- `id` is the hash of the audio, so the URL that serves it is content-addressed like every other piece of
-- audio and a re-render is a new id rather than new bytes behind an old one. The chapter and the spec are
-- unique together: one current recording per chapter per voice.
CREATE TABLE renditions (
    id          TEXT    PRIMARY KEY,
    chapter_id  TEXT    NOT NULL REFERENCES chapters (id) ON DELETE CASCADE,
    spec_json   TEXT    NOT NULL,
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
    UNIQUE (chapter_id, spec_json)
) STRICT;

CREATE INDEX renditions_chapter ON renditions (chapter_id);
