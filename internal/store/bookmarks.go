package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Bookmark is a place in a document worth coming back to: a sentence and a word within it, which is the
// same coordinate space a reading position uses (D37). Note is empty for a bookmark made in this slice;
// notes belong to annotations.
type Bookmark struct {
	ID         string
	DocID      string
	ChunkIdx   int
	ChapterIdx int
	WordIdx    int
	Note       string
	// Text is the sentence's own text, so a list can show where a bookmark is without loading a timeline.
	Text      string
	CreatedAt time.Time
}

const bookmarkColumns = `b.id, b.doc_id, k.idx, c.idx, b.word_idx, b.note, k.text, b.created_at`

// AddBookmark stores a bookmark on a sentence the document has. A sentence it does not have is ErrNotFound,
// the same answer a reading position gets. The id is the caller's, so a retried request can be told apart
// from a second bookmark.
func (s *Store) AddBookmark(ctx context.Context, id, docID string, chunkIdx, wordIdx int, note string, now time.Time) (Bookmark, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO bookmarks (id, doc_id, chunk_id, word_idx, note, created_at)
		 SELECT ?, doc_id, id, ?, ?, ? FROM chunks WHERE doc_id = ? AND idx = ?`,
		id, wordIdx, note, Stamp(now), docID, chunkIdx)
	if err != nil {
		return Bookmark{}, fmt.Errorf("add bookmark to %s: %w", docID, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Bookmark{}, ErrNotFound
	}
	return s.bookmark(ctx, id)
}

// bookmark reads one row back, with the chapter its sentence is in.
func (s *Store) bookmark(ctx context.Context, id string) (Bookmark, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	var b Bookmark
	var created string
	err := s.readDB().QueryRowContext(ctx,
		`SELECT `+bookmarkColumns+` FROM bookmarks b
		 JOIN chunks k ON k.id = b.chunk_id JOIN chapters c ON c.id = k.chapter_id
		 WHERE b.id = ?`, id).
		Scan(&b.ID, &b.DocID, &b.ChunkIdx, &b.ChapterIdx, &b.WordIdx, &b.Note, &b.Text, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Bookmark{}, ErrNotFound
	}
	if err != nil {
		return Bookmark{}, fmt.Errorf("read bookmark %s: %w", id, err)
	}
	b.CreatedAt = parseStamp(created)
	return b, nil
}

// Bookmarks lists a document's bookmarks in document order: sentence first, then word, then the order they
// were made, so two bookmarks on one sentence keep their story. A bookmark whose sentence is not there is
// left out rather than failing the list; deleting a sentence keeps its bookmarks alive by cascade, so in
// practice every row resolves.
func (s *Store) Bookmarks(ctx context.Context, docID string) ([]Bookmark, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT `+bookmarkColumns+` FROM bookmarks b
		 JOIN chunks k ON k.id = b.chunk_id JOIN chapters c ON c.id = k.chapter_id
		 WHERE b.doc_id = ? ORDER BY k.idx, b.word_idx, b.created_at, b.id`, docID)
	if err != nil {
		return nil, fmt.Errorf("list bookmarks of %s: %w", docID, err)
	}
	defer func() { _ = rows.Close() }()
	out := []Bookmark{}
	for rows.Next() {
		var b Bookmark
		var created string
		if err := rows.Scan(&b.ID, &b.DocID, &b.ChunkIdx, &b.ChapterIdx, &b.WordIdx, &b.Note, &b.Text, &created); err != nil {
			return nil, fmt.Errorf("read bookmark of %s: %w", docID, err)
		}
		b.CreatedAt = parseStamp(created)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list bookmarks of %s: %w", docID, err)
	}
	return out, nil
}

// DeleteBookmark removes one. ErrNotFound is a bookmark that was never there, or is already gone.
func (s *Store) DeleteBookmark(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM bookmarks WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete bookmark %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
