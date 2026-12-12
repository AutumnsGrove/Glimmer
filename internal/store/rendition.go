package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Rendition is a chapter recorded whole, by the paid fallback (D15, D35). It is the one kind of audio that is
// not made of segments: the engine can only be asked for a chapter, and what it returns cannot be appended.
type Rendition struct {
	// ID is the hash of the audio, so the URL that serves it is content-addressed like every other file.
	ID         string
	ChapterID  string
	SpecJSON   string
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

// PutRendition records a whole-chapter recording, replacing the chapter's previous one in the same voice. The
// old row is replaced rather than kept: the audio behind its id is still there if a player holds the URL, and
// the vault keeps the history that matters (S5).
func (s *Store) PutRendition(ctx context.Context, r Rendition, now time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO renditions (id, chapter_id, spec_json, audio_path, bytes, duration_ms, sample_rate, channels,
		                         timing_json, timing_kind, engine, model, voice, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (chapter_id, spec_json) DO UPDATE SET
		     id = excluded.id, audio_path = excluded.audio_path, bytes = excluded.bytes,
		     duration_ms = excluded.duration_ms, sample_rate = excluded.sample_rate,
		     channels = excluded.channels, timing_json = excluded.timing_json,
		     timing_kind = excluded.timing_kind, engine = excluded.engine, model = excluded.model,
		     voice = excluded.voice, created_at = excluded.created_at`,
		r.ID, r.ChapterID, r.SpecJSON, r.AudioPath, r.Bytes, r.DurationMS, r.SampleRate, r.Channels,
		r.TimingJSON, r.TimingKind, r.Engine, r.Model, r.Voice, Stamp(now))
	if err != nil {
		return fmt.Errorf("store rendition of chapter %s: %w", r.ChapterID, err)
	}
	return nil
}

// Rendition returns the chapter's recording in this voice, or ErrNotFound.
func (s *Store) Rendition(ctx context.Context, chapterID, specJSON string) (Rendition, error) {
	return s.rendition(ctx,
		`SELECT id, chapter_id, spec_json, audio_path, bytes, duration_ms, sample_rate, channels,
		        timing_json, timing_kind, engine, model, voice, created_at
		 FROM renditions WHERE chapter_id = ? AND spec_json = ?`, chapterID, specJSON)
}

// RenditionByID returns the recording with this audio hash, which is what the URL carries.
func (s *Store) RenditionByID(ctx context.Context, id string) (Rendition, error) {
	return s.rendition(ctx,
		`SELECT id, chapter_id, spec_json, audio_path, bytes, duration_ms, sample_rate, channels,
		        timing_json, timing_kind, engine, model, voice, created_at
		 FROM renditions WHERE id = ?`, id)
}

func (s *Store) rendition(ctx context.Context, query string, args ...any) (Rendition, error) {
	var r Rendition
	var created string
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&r.ID, &r.ChapterID, &r.SpecJSON, &r.AudioPath, &r.Bytes, &r.DurationMS, &r.SampleRate, &r.Channels,
		&r.TimingJSON, &r.TimingKind, &r.Engine, &r.Model, &r.Voice, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Rendition{}, ErrNotFound
	}
	if err != nil {
		return Rendition{}, fmt.Errorf("read rendition: %w", err)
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
		const head = `SELECT c.doc_id, c.idx, r.duration_ms
		              FROM renditions r JOIN chapters c ON c.id = r.chapter_id
		              WHERE r.spec_json = ? AND c.doc_id IN (`
		rows, err := s.db.QueryContext(ctx, head+marks+`)`, args...) //nolint:gosec // placeholders only; values are bound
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
