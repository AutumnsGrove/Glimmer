-- Migration 0006: what a whole-chapter recording cost (D36, issue #51).
--
-- A rendition is the only audio Glimmer pays for, and the rate belongs to the entry that answered rather than
-- to the document. Writing the bill down when the recording is made is what keeps a later price change from
-- rewriting history, and what makes "what did this book cost" a sum rather than an estimate.
--
-- Millionths of a dollar, not a float: the number is summed per chapter, per book and (later) per month, and
-- money that is added up should not drift. A recording from a box we own is zero, not null: it was made, and
-- it cost nothing.
ALTER TABLE renditions ADD COLUMN cost_micros INTEGER NOT NULL DEFAULT 0 CHECK (cost_micros >= 0);
