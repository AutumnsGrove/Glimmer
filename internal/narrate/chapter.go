package narrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/AutumnsGrove/vesper/internal/store"
	"github.com/AutumnsGrove/vesper/internal/text"
	"github.com/AutumnsGrove/vesper/internal/voice"
)

// ChapterSpeaker is the chain as the pipeline sees it when a chapter can be recorded whole. It is optional:
// a Speaker that is not one of these simply has no fallback to fall back to.
type ChapterSpeaker interface {
	SpeakChapter(ctx context.Context, req voice.Request) (voice.Result, error)
	CanSpeakChapter(model string) bool
}

// RenditionDir is where whole-chapter audio lives, beside the per-sentence files but in its own tree: a
// segment's file is addressed by its text, and this one by its sound.
const RenditionDir = "renditions"

// chapterWords maps the engine's words, which are offsets into the joined spoken text, back to offsets into
// the document. It is canonicalWords for a chapter: the same merge of overlapping words, but a word is found
// in its own sentence's piece and then shifted by the chunk's start, so the result carries the chunk and the
// word's place in it that resume needs.
func chapterWords(parts []chapterPart, words []voice.Word) ([]Word, error) {
	out := make([]Word, 0, len(words))
	index := map[string]int{}
	next := 0
	for _, w := range words {
		for next < len(parts) && w.Start >= parts[next].end {
			next++
		}
		if next >= len(parts) {
			return nil, fmt.Errorf("word %d..%d is past the end of the chapter", w.Start, w.End)
		}
		p := parts[next]
		start, end := w.Start-p.start, w.End-p.start
		if start < 0 {
			return nil, fmt.Errorf("word %d..%d starts before the sentence it is in", w.Start, w.End)
		}
		if end > p.end-p.start {
			end = p.end - p.start
		}
		span, ok := p.spoken.Canonical(text.Span{Start: start, End: end})
		if !ok || span.End > len(p.chunk.Text) {
			return nil, fmt.Errorf("word %d..%d has no place in the text", w.Start, w.End)
		}
		word := Word{
			Start: p.chunk.Start + span.Start, End: p.chunk.Start + span.End,
			StartMS: w.StartMS, EndMS: w.EndMS, Chunk: p.chunk.Idx, Index: index[p.chunk.ID],
		}
		if n := len(out); n > 0 && word.Start < out[n-1].End && out[n-1].Chunk == word.Chunk {
			out[n-1].End = max(out[n-1].End, word.End)
			out[n-1].EndMS = max(out[n-1].EndMS, word.EndMS)
			continue
		}
		index[p.chunk.ID]++
		out = append(out, word)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no words survived the mapping")
	}
	return out, nil
}

// chapterPart is one sentence's spoken text, where it sits in the joined text, and the chunk it came from.
type chapterPart struct {
	start, end int
	spoken     text.Spoken
	chunk      store.Chunk
}

// renderChapter records a whole chapter through the paid fallback: one request, one file, no segments (D15).
// It is only reached when no voice box could answer a sentence, and it writes the rendition before the row,
// so a row never points at a file that is not there.
func (s *Service) renderChapter(ctx context.Context, chapter store.Chapter, chunks []store.Chunk, spec Spec) error {
	speaker, ok := s.Speaker.(ChapterSpeaker)
	if !ok || !speaker.CanSpeakChapter(spec.Model) {
		return fmt.Errorf("%w: no entry can record a whole chapter", voice.ErrNoVoice)
	}

	var parts []chapterPart
	var joined strings.Builder
	for _, k := range chunks {
		if !Speakable(k.Text) {
			continue
		}
		spoken := text.Speak(k.Text)
		if strings.TrimSpace(spoken.Text) == "" {
			continue
		}
		if joined.Len() > 0 {
			joined.WriteByte(' ')
		}
		start := joined.Len()
		joined.WriteString(spoken.Text)
		parts = append(parts, chapterPart{start: start, end: joined.Len(), spoken: spoken, chunk: k})
	}
	if len(parts) == 0 {
		return nil
	}

	res, err := speaker.SpeakChapter(ctx, voice.Request{Text: joined.String(), Model: spec.Model, Voice: spec.Voice})
	if err != nil {
		return err
	}
	words, err := chapterWords(parts, res.Words)
	if err != nil {
		return fmt.Errorf("map the engine's words back to the chapter: %w", err)
	}
	timing, err := json.Marshal(words)
	if err != nil {
		return fmt.Errorf("encode the chapter's timings: %w", err)
	}

	sum := sha256.Sum256(res.Audio)
	id := hex.EncodeToString(sum[:])
	rel := filepath.Join(AudioDir, RenditionDir, id+".mp3")
	if err := writeFile(filepath.Join(s.DataDir, rel), res.Audio); err != nil {
		return err
	}
	return s.Store.PutRendition(ctx, store.Rendition{
		ID: id, ChapterID: chapter.ID, SpecJSON: SegmentSpecJSON(spec.Model, spec.Voice),
		AudioPath: rel, Bytes: len(res.Audio), DurationMS: res.DurationMS, SampleRate: res.SampleRate,
		Channels: res.Channels, TimingJSON: string(timing), TimingKind: "word",
		Engine: res.Engine, Model: res.Model, Voice: res.Voice,
	}, s.now())
}
