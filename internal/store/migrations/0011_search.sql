-- Migration 0011: search inside a book (#70, D50).
--
-- An FTS5 index over the sentences, kept by triggers from the `chunks` table it describes. It holds no text of
-- its own (`content='chunks'`), so it is a few words of index per sentence and nothing a reparse (D48) can leave
-- pointing at old offsets: replacing a document's sentences deletes and inserts the rows, the triggers update
-- the index in the same transaction, and a hit is always read back from the live `chunks` row.
--
-- `doc_id` is carried unindexed so one book's search does not wade through the rest of the library.
-- The tokenizer folds case and accents, which is what a reader typing "cafe" for a book that says "café" wants.
CREATE VIRTUAL TABLE chunks_fts USING fts5 (
    text,
    doc_id UNINDEXED,
    content = 'chunks',
    content_rowid = 'rowid',
    tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER chunks_fts_insert AFTER INSERT ON chunks BEGIN
    INSERT INTO chunks_fts (rowid, text, doc_id) VALUES (new.rowid, new.text, new.doc_id);
END;

CREATE TRIGGER chunks_fts_delete AFTER DELETE ON chunks BEGIN
    INSERT INTO chunks_fts (chunks_fts, rowid, text, doc_id) VALUES ('delete', old.rowid, old.text, old.doc_id);
END;

CREATE TRIGGER chunks_fts_update AFTER UPDATE OF text, doc_id ON chunks BEGIN
    INSERT INTO chunks_fts (chunks_fts, rowid, text, doc_id) VALUES ('delete', old.rowid, old.text, old.doc_id);
    INSERT INTO chunks_fts (rowid, text, doc_id) VALUES (new.rowid, new.text, new.doc_id);
END;

-- Books already on the shelf are indexed once, here.
INSERT INTO chunks_fts (chunks_fts) VALUES ('rebuild');
