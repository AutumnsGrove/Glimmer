-- Migration 0012: a re-narrate is a fresh take of one chapter (D56).
--
-- Segment ids are content-addressed by sha256(text + spec), so recording the same sentence in the same voice
-- again would return the existing segment. A take number in the spec makes a fresh take new audio, and
-- recording it under this row lets a finished take become the one that plays without deleting the old one
-- from the vault (D9). A chapter with no row here is on take 0, the spec a recording had before takes existed.
CREATE TABLE chapter_takes (
    chapter_id TEXT    NOT NULL REFERENCES chapters (id) ON DELETE CASCADE,
    model      TEXT    NOT NULL,
    voice      TEXT    NOT NULL,
    take       INTEGER NOT NULL CHECK (take >= 1),
    spec_json  TEXT    NOT NULL,
    PRIMARY KEY (chapter_id, model, voice)
) STRICT;
