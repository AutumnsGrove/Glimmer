-- Migration 0007: annotations, a range of the text and an optional note (S7, D38).
--
-- A highlight is two byte offsets into docs.text plus a note, never an edit to the text (D18). Offsets are
-- UTF-8 byte offsets, the one coordinate space the whole system uses (D25). `quote` is the text the range
-- held when it was made, so a reparse (#42) can remap an annotation by its words rather than trust an offset
-- that has moved; a row whose quote no longer matches is reported stale, never dropped.
--
-- `color` is one of the four mark colors; the server refuses any other, and the CHECK keeps a second writer
-- from storing one. The table cascades with its document, the way bookmarks and positions do.
CREATE TABLE annotations (
    id         TEXT    PRIMARY KEY,
    doc_id     TEXT    NOT NULL REFERENCES docs (id) ON DELETE CASCADE,
    start_off  INTEGER NOT NULL CHECK (start_off >= 0),
    end_off    INTEGER NOT NULL CHECK (end_off > start_off),
    quote      TEXT    NOT NULL,
    note       TEXT    NOT NULL DEFAULT '',
    color      TEXT    NOT NULL CHECK (color IN ('sky', 'rose', 'green', 'violet')),
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
) STRICT;

CREATE INDEX annotations_doc ON annotations (doc_id, start_off);
