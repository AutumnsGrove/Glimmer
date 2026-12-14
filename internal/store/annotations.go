package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Annotation is a range of a document's text and an optional note: a highlight. The offsets are UTF-8 byte
// offsets into Document.Text, the one coordinate space the system uses (D25), and Quote is the text the range
// held when it was made, so a reparse can remap it by its words (D38).
type Annotation struct {
	ID        string
	DocID     string
	Start     int
	End       int
	Quote     string
	Note      string
	Color     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

const annotationColumns = `id, doc_id, start_off, end_off, quote, note, color, created_at, updated_at`

// AddAnnotation stores a highlight. max is the document's cap; the count and the insert share one
// transaction, so two requests cannot both see room for the last one. ErrTooMany is a document at its cap.
func (s *Store) AddAnnotation(ctx context.Context, a Annotation, now time.Time, max int) (Annotation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Annotation{}, fmt.Errorf("begin annotation insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM annotations WHERE doc_id = ?", a.DocID).Scan(&n); err != nil {
		return Annotation{}, fmt.Errorf("count annotations of %s: %w", a.DocID, err)
	}
	if max > 0 && n >= max {
		return Annotation{}, ErrTooMany
	}
	a.CreatedAt, a.UpdatedAt = now.UTC(), now.UTC()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO annotations (id, doc_id, start_off, end_off, quote, note, color, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.DocID, a.Start, a.End, a.Quote, a.Note, a.Color, Stamp(a.CreatedAt), Stamp(a.UpdatedAt)); err != nil {
		return Annotation{}, fmt.Errorf("insert annotation on %s: %w", a.DocID, err)
	}
	if err := tx.Commit(); err != nil {
		return Annotation{}, fmt.Errorf("commit annotation on %s: %w", a.DocID, err)
	}
	return a, nil
}

// Annotations lists a document's highlights in text order, then id so two at the same start are stable.
// Overlapping annotations are allowed and are not an error.
func (s *Store) Annotations(ctx context.Context, docID string) ([]Annotation, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT `+annotationColumns+` FROM annotations WHERE doc_id = ? ORDER BY start_off, id`, docID)
	if err != nil {
		return nil, fmt.Errorf("list annotations of %s: %w", docID, err)
	}
	defer func() { _ = rows.Close() }()
	out := []Annotation{}
	for rows.Next() {
		a, err := scanAnnotation(rows)
		if err != nil {
			return nil, fmt.Errorf("read annotation of %s: %w", docID, err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list annotations of %s: %w", docID, err)
	}
	return out, nil
}

// Annotation reads one row.
func (s *Store) Annotation(ctx context.Context, id string) (Annotation, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	row := s.readDB().QueryRowContext(ctx, `SELECT `+annotationColumns+` FROM annotations WHERE id = ?`, id)
	a, err := scanAnnotation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Annotation{}, ErrNotFound
	}
	if err != nil {
		return Annotation{}, fmt.Errorf("read annotation %s: %w", id, err)
	}
	return a, nil
}

// UpdateAnnotation changes a highlight's color and note. The offsets never move: a highlight is where it is.
func (s *Store) UpdateAnnotation(ctx context.Context, id, color, note string, now time.Time) (Annotation, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE annotations SET color = ?, note = ?, updated_at = ? WHERE id = ?`,
		color, note, Stamp(now), id)
	if err != nil {
		return Annotation{}, fmt.Errorf("update annotation %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Annotation{}, ErrNotFound
	}
	return s.Annotation(ctx, id)
}

// DeleteAnnotation removes one. ErrNotFound is a highlight that was never there, or is already gone.
func (s *Store) DeleteAnnotation(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM annotations WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete annotation %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// scanAnnotation reads one row in annotationColumns order.
func scanAnnotation(row interface{ Scan(...any) error }) (Annotation, error) {
	var a Annotation
	var created, updated string
	if err := row.Scan(&a.ID, &a.DocID, &a.Start, &a.End, &a.Quote, &a.Note, &a.Color, &created, &updated); err != nil {
		return Annotation{}, err
	}
	a.CreatedAt, a.UpdatedAt = parseStamp(created), parseStamp(updated)
	return a, nil
}
