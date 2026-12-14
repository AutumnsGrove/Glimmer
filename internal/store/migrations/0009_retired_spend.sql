-- Migration 0009: what a recording cost survives the recording (D36, D48).
--
-- A whole-chapter rendition is the one audio that is paid for, and its bill is a row of `renditions`, which
-- hangs on a chapter. A reparse replaces the chapters, so the rows go with them, and the audio they hold was
-- cut for text that may no longer be there. The money is spent either way. Before a reparse removes a chapter's
-- renditions, what they cost is written here, against the document and the chapter's place in it, so a book
-- reads as costing what it cost. The audio files stay in the vault, as they do when a document is deleted.
--
-- Cascades with the document: a deleted document takes its history with it, as its renditions always did.
CREATE TABLE retired_spend (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    doc_id      TEXT    NOT NULL REFERENCES docs (id) ON DELETE CASCADE,
    chapter_idx INTEGER NOT NULL CHECK (chapter_idx >= 0),
    cost_micros INTEGER NOT NULL CHECK (cost_micros >= 0),
    retired_at  TEXT    NOT NULL
) STRICT;

CREATE INDEX retired_spend_doc ON retired_spend (doc_id);
