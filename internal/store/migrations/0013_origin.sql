-- Migration 0013: a document knows which app sent it (D62).
--
-- `origin` is the bearer consumer name for a document that arrived through the service API (GLIMMER_TOKEN_HARBOR
-- gives "harbor"), and empty for one added in Glimmer. It is not `source_kind`, which says how it arrived: a
-- paste, a link, a file or an epub. Documents added before this migration have no origin and stay in Mine until
-- an operator gives them one with `glimmer origin`.
ALTER TABLE docs ADD COLUMN origin TEXT NOT NULL DEFAULT '';
