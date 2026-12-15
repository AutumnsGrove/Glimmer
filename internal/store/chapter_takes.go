package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ChapterTake is a chapter's current fresh take for one model and voice: the take number and the exact segment
// spec JSON recordings in that take are addressed by. A chapter that has never been re-narrated in that spec
// has take 0 and an empty spec, which means the caller's default spec (D56).
func (s *Store) ChapterTake(ctx context.Context, chapterID, model, voice string) (int, string, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	var take int
	var spec string
	err := s.readDB().QueryRowContext(ctx,
		`SELECT take, spec_json FROM chapter_takes WHERE chapter_id = ? AND model = ? AND voice = ?`,
		chapterID, model, voice).Scan(&take, &spec)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", fmt.Errorf("read the take of chapter %s: %w", chapterID, err)
	}
	return take, spec, nil
}

// ChapterSpecOverrides returns the stored take spec for every chapter of doc that has been re-narrated in this
// model and voice, keyed by chapter index. Chapters absent from the map use the caller's default spec, so the
// common case reads nothing and every query can pass the default as its fallback.
func (s *Store) ChapterSpecOverrides(ctx context.Context, docID, model, voice string) (map[int]string, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT c.idx, t.spec_json FROM chapter_takes t JOIN chapters c ON c.id = t.chapter_id
		 WHERE c.doc_id = ? AND t.model = ? AND t.voice = ?`, docID, model, voice)
	if err != nil {
		return nil, fmt.Errorf("read the takes of %s: %w", docID, err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int]string{}
	for rows.Next() {
		var idx int
		var spec string
		if err := rows.Scan(&idx, &spec); err != nil {
			return nil, fmt.Errorf("read a chapter take: %w", err)
		}
		out[idx] = spec
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read chapter takes: %w", err)
	}
	return out, nil
}

// SetChapterTake makes a completed fresh take the one a chapter's timeline reads. It runs after the chapter
// has been recorded whole, so a failed or stopped re-narrate leaves the previous take in place.
func (s *Store) SetChapterTake(ctx context.Context, chapterID, model, voice string, take int, specJSON string) error {
	if take < 1 {
		return fmt.Errorf("chapter take must be at least 1, got %d", take)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO chapter_takes (chapter_id, model, voice, take, spec_json) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (chapter_id, model, voice) DO UPDATE SET take = excluded.take, spec_json = excluded.spec_json`,
		chapterID, model, voice, take, specJSON)
	if err != nil {
		return fmt.Errorf("record the take of chapter %s: %w", chapterID, err)
	}
	return nil
}
