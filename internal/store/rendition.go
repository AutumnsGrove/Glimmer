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
	// ID is the hash of the audio and its spec, so the URL that serves it is content-addressed like every other
	// file and the same bytes in a fresh take are a separate row (D56).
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
	// CostMicros is what this part was billed at, in millionths of a dollar, recorded when it was made (D36).
	// Zero for a recording from a box we own.
	CostMicros int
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
		                         cost_micros, sample_rate, channels, timing_json, timing_kind, engine, model, voice,
		                         created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (chapter_id, spec_json, part) DO UPDATE SET
		     id = excluded.id, parts_total = excluded.parts_total, audio_path = excluded.audio_path,
		     bytes = excluded.bytes, duration_ms = excluded.duration_ms, cost_micros = excluded.cost_micros,
		     sample_rate = excluded.sample_rate, channels = excluded.channels,
		     timing_json = excluded.timing_json, timing_kind = excluded.timing_kind,
		     engine = excluded.engine, model = excluded.model, voice = excluded.voice,
		     created_at = excluded.created_at`,
		r.ID, r.ChapterID, r.SpecJSON, r.Part, r.PartsTotal, r.AudioPath, r.Bytes, r.DurationMS, r.CostMicros,
		r.SampleRate, r.Channels, r.TimingJSON, r.TimingKind, r.Engine, r.Model, r.Voice, Stamp(now))
	if err != nil {
		return fmt.Errorf("store rendition of chapter %s part %d: %w", r.ChapterID, r.Part, err)
	}
	return nil
}

// Renditions returns the chapter's recording in this voice, in part order. An empty list is ErrNotFound's
// meaning: nothing recorded whole.
func (s *Store) Renditions(ctx context.Context, chapterID, specJSON string) ([]Rendition, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT id, chapter_id, spec_json, part, parts_total, audio_path, bytes, duration_ms, cost_micros,
		        sample_rate, channels, timing_json, timing_kind, engine, model, voice, created_at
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
	ctx, cancel := readCtx(ctx)
	defer cancel()
	r, err := scanRendition(s.readDB().QueryRowContext(ctx,
		`SELECT id, chapter_id, spec_json, part, parts_total, audio_path, bytes, duration_ms, cost_micros,
		        sample_rate, channels, timing_json, timing_kind, engine, model, voice, created_at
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
		&r.DurationMS, &r.CostMicros, &r.SampleRate, &r.Channels, &r.TimingJSON, &r.TimingKind, &r.Engine,
		&r.Model, &r.Voice, &created)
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
func (s *Store) RenditionDurations(ctx context.Context, docIDs []string, model, voice, specJSON string) ([]RenditionDuration, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	var out []RenditionDuration
	const batch = 200
	for start := 0; start < len(docIDs); start += batch {
		part := docIDs[start:min(start+batch, len(docIDs))]
		args := make([]any, 0, len(part)+3)
		args = append(args, model, voice, specJSON)
		for _, id := range part {
			args = append(args, id)
		}
		marks := "?" + strings.Repeat(",?", len(part)-1)
		// Only a complete set counts: a failure part-way through leaves the parts that succeeded, and a chapter
		// missing its end is not narrated. HAVING is the completeness check (every part from zero, no gaps).
		// A chapter re-narrated into a fresh take has its own spec in chapter_takes (D56); the default is the
		// fallback for every other chapter.
		const head = `SELECT c.doc_id, c.idx, SUM(r.duration_ms)
		              FROM renditions r JOIN chapters c ON c.id = r.chapter_id
		              LEFT JOIN chapter_takes t ON t.chapter_id = c.id AND t.model = ? AND t.voice = ?
		              WHERE r.spec_json = COALESCE(t.spec_json, ?) AND c.doc_id IN (`
		const tail = `) GROUP BY c.doc_id, c.idx
		                HAVING COUNT(*) = MAX(r.parts_total) AND MIN(r.part) = 0`
		//nolint:gosec // only "?" placeholders are joined in; every value is bound
		rows, err := s.readDB().QueryContext(ctx, head+marks+tail, args...)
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

// SpentBy is what the paid fallback was billed for each of these documents, in millionths of a dollar.
//
// It sums the rows rather than recomputing from a rate, because a rate changes and the boxes are free: what a
// recording cost is what it cost when it was made (D36). Every voice is counted, since the question is about
// the money and not about which entry took it.
func (s *Store) SpentBy(ctx context.Context, docIDs []string) (map[string]int, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	out := make(map[string]int, len(docIDs))
	const batch = 200
	for start := 0; start < len(docIDs); start += batch {
		part := docIDs[start:min(start+batch, len(docIDs))]
		args := make([]any, 0, len(part))
		for _, id := range part {
			args = append(args, id)
		}
		marks := "?" + strings.Repeat(",?", len(part)-1)
		// What a reparse retired counts too: the money was spent on a recording whose chapter was replaced.
		const query = `SELECT doc_id, SUM(micros) FROM (
		                   SELECT c.doc_id AS doc_id, r.cost_micros AS micros
		                   FROM renditions r JOIN chapters c ON c.id = r.chapter_id WHERE c.doc_id IN (`
		const middle = `)
		                   UNION ALL
		                   SELECT doc_id, cost_micros FROM retired_spend WHERE doc_id IN (`
		//nolint:gosec // only "?" placeholders are joined in; every value is bound
		rows, err := s.readDB().QueryContext(ctx, query+marks+middle+marks+`)) GROUP BY doc_id`, append(args, args...)...)
		if err != nil {
			return nil, fmt.Errorf("read what narration cost: %w", err)
		}
		for rows.Next() {
			var id string
			var micros int
			if scanErr := rows.Scan(&id, &micros); scanErr != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("read what narration cost: %w", scanErr)
			}
			out[id] = micros
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("read what narration cost: %w", err)
		}
	}
	return out, nil
}

// SpentByChapter is the same sum, split by chapter index, for one document.
func (s *Store) SpentByChapter(ctx context.Context, docID string) (map[int]int, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT idx, SUM(micros) FROM (
		     SELECT c.idx AS idx, r.cost_micros AS micros
		     FROM renditions r JOIN chapters c ON c.id = r.chapter_id WHERE c.doc_id = ?
		     UNION ALL
		     SELECT chapter_idx, cost_micros FROM retired_spend WHERE doc_id = ?) GROUP BY idx`, docID, docID)
	if err != nil {
		return nil, fmt.Errorf("read what each chapter of %s cost: %w", docID, err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int]int{}
	for rows.Next() {
		var idx, micros int
		if err := rows.Scan(&idx, &micros); err != nil {
			return nil, fmt.Errorf("read what each chapter of %s cost: %w", docID, err)
		}
		out[idx] = micros
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read what each chapter of %s cost: %w", docID, err)
	}
	return out, nil
}
