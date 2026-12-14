-- Migration 0010: a document knows its author (#87, the part that needs no network).
--
-- An epub's package file names its creator, and the parser has always read it; it was thrown away after the
-- parse. Kept here it is catalogue data on the row, like the title: shown on the shelf, never used to find or
-- to hash anything. Empty for a paste, a link and a book that names nobody, and for every book added before
-- this migration until it is read again (a reparse fills it in, D48).
ALTER TABLE docs ADD COLUMN author TEXT NOT NULL DEFAULT '';
