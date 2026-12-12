package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Rendition is one part of a chapter recorded whole, by the paid fallback (D15, D35). It is the one kind of
// audio that is not made of segments: the engine can only be asked for a chapter, and what it returns cannot
// be appended, so a chapter past the model's reach arrives as ordered parts the player walks through.
type Rendition struct {
	// ID is the hash of the audio, so the URL that serves it is content-addressed like every other file.
	ID        string
	ChapterID string
	SpecJSON  string
	// Part is its place in the chapter, from zero, and PartsTotal is the plan it belongs to. A part already
	// recorded under the same plan is never asked for again, which is what keeps a retry after a failure from
	// buying the whole chapter twice.
	Part       int
	PartsTotal int
	AudioPath  string
	Bytes      int
	DurationMS int
	SampleRate int
	Channels   int
	TimingJSON string
	TimingKind string
	Engine     string
	Model      string
	Voice      string
	CreatedAt  time.Time
}

// PutRendition records one part of a whole-chapter recording. A part is upserted rather than duplicated: the
// same part under the same plan is the same recording, and the audio behind a replaced row's id is still
// there for a player holding the URL.
func (s *Store) PutRendition(ctx context.Context, r Rendition, now time.Time) error {
	if r.PartsTotal < 1 {
		r.PartsTotal = 1 // the zero value is a single-part recording, not a mistake
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO renditions (id, chapter_id, spec_json, part, parts_total, audio_path, bytes, duration_ms,
		                         sample_rate, channels, timing_json, timing_kind, engine, model, voice, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (chapter_id, spec_json, part) DO UPDATE SET
		     id = excluded.id, parts_total = excluded.parts_total, audio_path = excluded.audio_path,
		     bytes = excluded.bytes, duration_ms = excluded.duration_ms,
		     sample_rate = excluded.sample_rate, channels = excluded.channels,
		     timing_json = excluded.timing_json, timing_kind = excluded.timing_kind,
		     engine = excluded.engine, model = excluded.model, voice = excluded.voice,
		     created_at = excluded.created_at`,
		r.ID, r.ChapterID, r.SpecJSON, r.Part, r.PartsTotal, r.AudioPath, r.Bytes, r.DurationMS, r.SampleRate,
		r.Channels, r.TimingJSON, r.TimingKind, r.Engine, r.Model, r.Voice, Stamp(now))
	if err != nil {
		return fmt.Errorf("store rendition of chapter %s part %d: %w", r.ChapterID, r.Part, err)
	}
	return nil
}

// Renditions returns the chapter's recording in this voice, in part order. An empty list is ErrNotFound's
// meaning: nothing recorded whole.
func (s *Store) Renditions(ctx context.Context, chapterID, specJSON string) ([]Rendition, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, chapter_id, spec_json, part, parts_total, audio_path, bytes, duration_ms, sample_rate,
		        channels, timing_json, timing_kind, engine, model, voice, created_at
		 FROM renditions WHERE chapter_id = ? AND spec_json = ? ORDER BY part`, chapterID, specJSON)
	if err != nil {
		return nil, fmt.Errorf("read renditions of chapter %s: %w", chapterID, err)
	}
	defer func() { _ = rows.Close() }()
	var out []Rendition
	for rows.Next() {
		r, err := scanRendition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read renditions of chapter %s: %w", chapterID, err)
	}
	return out, nil
}

// DeleteRenditionParts removes the parts at or past from, which is how a re-render that produced fewer parts
// than the last one stops serving the leftovers.
func (s *Store) DeleteRenditionParts(ctx context.Context, chapterID, specJSON string, from int) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM renditions WHERE chapter_id = ? AND spec_json = ? AND part >= ?`,
		chapterID, specJSON, from)
	if err != nil {
		return fmt.Errorf("remove stale rendition parts of chapter %s: %w", chapterID, err)
	}
	return nil
}

// RenditionByID returns the part with this audio hash, which is what the URL carries.
func (s *Store) RenditionByID(ctx context.Context, id string) (Rendition, error) {
	r, err := scanRendition(s.db.QueryRowContext(ctx,
		`SELECT id, chapter_id, spec_json, part, parts_total, audio_path, bytes, duration_ms, sample_rate,
		        channels, timing_json, timing_kind, engine, model, voice, created_at
		 FROM renditions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Rendition{}, ErrNotFound
	}
	return r, err
}

// rowScanner is what both QueryRow and Rows can do, so one function reads a rendition either way.
type rowScanner interface{ Scan(...any) error }

func scanRendition(row rowScanner) (Rendition, error) {
	var r Rendition
	var created string
	err := row.Scan(&r.ID, &r.ChapterID, &r.SpecJSON, &r.Part, &r.PartsTotal, &r.AudioPath, &r.Bytes,
		&r.DurationMS, &r.SampleRate, &r.Channels, &r.TimingJSON, &r.TimingKind, &r.Engine, &r.Model,
		&r.Voice, &created)
	if err != nil {
		return Rendition{}, err
	}
	r.CreatedAt = parseStamp(created)
	return r, nil
}

// RenditionDuration is one chapter that is recorded whole, with the length of its audio.
type RenditionDuration struct {
	DocID      string
	ChapterIdx int
	DurationMS int
}

// RenditionDurations lists the chapters of these documents that are recorded whole in this voice. It is the
// cheap query the narration counts need: a chapter with a rendition is done, whatever its sentences say,
// because there are no sentence rows to look at.
func (s *Store) RenditionDurations(ctx context.Context, docIDs []string, specJSON string) ([]RenditionDuration, error) {
	var out []RenditionDuration
	const batch = 200
	for start := 0; start < len(docIDs); start += batch {
		part := docIDs[start:min(start+batch, len(docIDs))]
		args := make([]any, 0, len(part)+1)
		args = append(args, specJSON)
		for _, id := range part {
			args = append(args, id)
		}
		marks := "?" + strings.Repeat(",?", len(part)-1)
		// Only a complete set counts: a failure part-way through leaves the parts that succeeded, and a chapter
		// missing its end is not narrated. HAVING is the completeness check (every part from zero, no gaps).
		const head = `SELECT c.doc_id, c.idx, SUM(r.duration_ms)
		              FROM renditions r JOIN chapters c ON c.id = r.chapter_id
		              WHERE r.spec_json = ? AND c.doc_id IN (`
		const tail = `) GROUP BY c.doc_id, c.idx
		                HAVING COUNT(*) = MAX(r.parts_total) AND MIN(r.part) = 0`
		//nolint:gosec // only "?" placeholders are joined in; every value is bound
		rows, err := s.db.QueryContext(ctx, head+marks+tail, args...)
		if err != nil {
			return nil, fmt.Errorf("read whole-chapter renditions: %w", err)
		}
		for rows.Next() {
			var d RenditionDuration
			if scanErr := rows.Scan(&d.DocID, &d.ChapterIdx, &d.DurationMS); scanErr != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("read whole-chapter rendition: %w", scanErr)
			}
			out = append(out, d)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("read whole-chapter renditions: %w", err)
		}
	}
	return out, nil
}
