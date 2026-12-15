package narrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/text"
	"github.com/AutumnsGrove/glimmer/internal/voice"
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

// maxChapterRequest is how much text one paid request may carry. The model reads about three thousand words
// and its buffered answer has a cap of its own (D15), so a chapter is requested in parts of at most this many
// characters. It is deliberately below the driver's own ceiling: a part that is refused for size after being
// sent is a charge with nothing to show for it.
const maxChapterRequest = 12_000

// chapterPart is one sentence's spoken text, where it sits in the request being made, and the chunk it came
// from.
type chapterPart struct {
	start, end int
	spoken     text.Spoken
	chunk      store.Chunk
}

// chapterSentence is a sentence waiting to be packed into a request.
type chapterSentence struct {
	spoken text.Spoken
	chunk  store.Chunk
}

// chapterWords maps the engine's words, which are offsets into the joined spoken text of one request, back to
// offsets into the document. It is canonicalWords for a chapter: the same merge of overlapping words, but a
// word is found in its own sentence's piece and then shifted by the chunk's start, so the result carries the
// chunk and the word's place in it that resume needs.
func chapterWords(parts []chapterPart, words []voice.Word) ([]Word, error) {
	out := make([]Word, 0, len(words))
	index := map[string]int{}
	next := 0
	for _, w := range words {
		for next < len(parts) && w.Start >= parts[next].end {
			next++
		}
		if next >= len(parts) {
			return nil, fmt.Errorf("word %d..%d is past the end of the request", w.Start, w.End)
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

// recordedWhole reports whether a set of rendition parts is the whole chapter: every part from zero, and no
// plan longer than the set. A failure part-way through leaves the parts that succeeded, and those must never
// read as a finished chapter.
func recordedWhole(parts []store.Rendition) bool {
	if len(parts) == 0 {
		return false
	}
	for i, p := range parts {
		if p.Part != i || p.PartsTotal != len(parts) {
			return false
		}
	}
	return true
}

// timingChunks is the first and last chunk a stored part's words point at, which is how a part proves it was
// cut from the same sentences as the plan being asked for now.
func timingChunks(raw string) (first, last int, ok bool) {
	var words []Word
	if err := json.Unmarshal([]byte(raw), &words); err != nil || len(words) == 0 {
		return 0, 0, false
	}
	return words[0].Chunk, words[len(words)-1].Chunk, true
}

// packSentences groups sentences into requests that each fit the model's reach, in order. A sentence longer
// than the whole budget is a request on its own: splitting inside a sentence would need its own offsets, and
// the driver's message about a chapter that is too long is the honest answer for that one.
func packSentences(sentences []chapterSentence, max int) [][]chapterSentence {
	var groups [][]chapterSentence
	var current []chapterSentence
	size := 0
	for _, s := range sentences {
		n := len(s.spoken.Text)
		if len(current) > 0 && size+1+n > max {
			groups = append(groups, current)
			current, size = nil, 0
		}
		if len(current) > 0 {
			size++ // the space the joined text puts between sentences
		}
		current = append(current, s)
		size += n
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}
	return groups
}

// runPaid runs a job that explicitly asked for the paid voice: every chapter that is not already recorded
// whole (or finished from segments) is rendered through the chapter entry, skipping the sentence boxes and the
// auto fallthrough entirely (D55). A chapter already complete from free segments is not bought again, because
// this still asks for what is not recorded yet rather than re-recording what is.
func (s *Service) runPaid(ctx context.Context, job store.Job, spec Spec, todo []store.Chunk, have map[string]store.Segment, total int, specs func(int) string) error {
	chapterSpeaker, ok := s.Speaker.(ChapterSpeaker)
	if !ok || !chapterSpeaker.CanSpeakChapter(spec.Model) {
		return fmt.Errorf("%w: no paid voice is configured for model %q", ErrInvalid, spec.Model)
	}
	chapters, err := s.Store.Chapters(ctx, job.DocID)
	if err != nil {
		return err
	}
	byChapter := make([][]store.Chunk, len(chapters))
	for _, k := range todo {
		if k.ChapterIdx < 0 || k.ChapterIdx >= len(chapters) {
			return fmt.Errorf("chunk %d claims chapter %d, which the document does not have", k.Idx, k.ChapterIdx)
		}
		byChapter[k.ChapterIdx] = append(byChapter[k.ChapterIdx], k)
	}

	// Chapters already recorded cost nothing, whether from segments or from a whole-chapter rendition. Count
	// them first so the progress bar starts where the work does.
	done := 0
	covered := make([]bool, len(chapters))
	for idx, chapter := range chapters {
		list := byChapter[idx]
		if len(list) == 0 {
			continue
		}
		if chapterSegmented(list, have, specs(idx)) {
			covered[idx] = true
			done += len(list)
			continue
		}
		existing, found := s.Store.Renditions(ctx, chapter.ID, specs(idx))
		if found != nil {
			return fmt.Errorf("read chapter %d renditions of %q: %w", idx+1, job.DocID, found)
		}
		if recordedWhole(existing) {
			covered[idx] = true
			done += len(list)
		}
	}
	if progressErr := s.Store.SetJobProgress(ctx, job.ID, done, total); progressErr != nil {
		return progressErr
	}

	for idx, chapter := range chapters {
		list := byChapter[idx]
		if len(list) == 0 || covered[idx] {
			continue
		}
		if err := s.renderChapter(ctx, chapter, list, spec, specs(idx)); err != nil {
			return fmt.Errorf("chapter %d of %q: %w", idx+1, job.DocID, err)
		}
		done += len(list)
		if progressErr := s.Store.SetJobProgress(ctx, job.ID, done, total); progressErr != nil {
			return progressErr
		}
	}
	return s.Store.SetJobProgress(ctx, job.ID, total, total)
}

// chapterSegmented reports whether every speakable chunk in a chapter already has its segment in this spec.
func chapterSegmented(list []store.Chunk, have map[string]store.Segment, segSpec string) bool {
	for _, k := range list {
		if _, ok := have[SegmentID(k.Text, segSpec)]; !ok {
			return false
		}
	}
	return true
}

// renderChapter records a chapter through the paid fallback: one request per part that fits the model, one
// file per part, no segments (D15, D35). A part already stored under the same plan is not bought again, so a
// retry after a failure costs only the parts that are missing.
//
// Two jobs can be rendering the same chapter at once (an auto job falling through while a paid job runs), so
// chapter renders are serialised in the service's flight table keyed by chapter and spec. The second caller
// waits and then sees the stored parts instead of buying the chapter again.
func (s *Service) renderChapter(ctx context.Context, chapter store.Chapter, chunks []store.Chunk, spec Spec, segSpec string) error {
	return s.flight.do(ctx, "chapter:"+chapter.ID+":"+segSpec, func() error {
		return s.renderChapterLocked(ctx, chapter, chunks, spec, segSpec)
	})
}

// renderChapterLocked is renderChapter's body, run under the chapter's flight key. It re-reads what is stored
// after any wait, so a chapter another job finished from segments or a whole rendition while this one queued
// is never bought again.
func (s *Service) renderChapterLocked(ctx context.Context, chapter store.Chapter, chunks []store.Chunk, spec Spec, segSpec string) error {
	speaker, ok := s.Speaker.(ChapterSpeaker)
	if !ok || !speaker.CanSpeakChapter(spec.Model) {
		return fmt.Errorf("%w: no entry can record a whole chapter", voice.ErrNoVoice)
	}

	var sentences []chapterSentence
	for _, k := range chunks {
		if !Speakable(k.Text) {
			continue
		}
		spoken := text.Speak(k.Text)
		if strings.TrimSpace(spoken.Text) == "" {
			continue
		}
		sentences = append(sentences, chapterSentence{spoken: spoken, chunk: k})
	}
	if len(sentences) == 0 {
		return nil
	}

	// Another job may have finished every sentence of this chapter from segments while this one waited for its
	// turn. The free path's audio is what the player reads then, so do not buy the chapter.
	ids := make([]string, len(sentences))
	for i, sentence := range sentences {
		ids[i] = SegmentID(sentence.chunk.Text, segSpec)
	}
	have, err := s.Store.Segments(ctx, ids)
	if err != nil {
		return fmt.Errorf("read segments of chapter %q: %w", chapter.ID, err)
	}
	if chapterSegmentedSentences(sentences, have, segSpec) {
		return nil
	}

	groups := packSentences(sentences, maxChapterRequest)
	existing, err := s.Store.Renditions(ctx, chapter.ID, segSpec)
	if err != nil {
		return fmt.Errorf("read renditions of chapter %q: %w", chapter.ID, err)
	}
	stored := map[int]bool{}
	for _, r := range existing {
		if r.PartsTotal != len(groups) || r.Part < 0 || r.Part >= len(groups) {
			continue
		}
		// Only a part from the same plan is the same part: the same total, and the same sentences at both
		// ends. The second half is what keeps a changed budget from reusing a part cut at a different
		// sentence, whose timings would then point into text it never read.
		group := groups[r.Part]
		first, last, ok := timingChunks(r.TimingJSON)
		if ok && first == group[0].chunk.Idx && last == group[len(group)-1].chunk.Idx {
			stored[r.Part] = true
		}
	}

	for i, group := range groups {
		if stored[i] {
			continue
		}
		if err := s.renderPart(ctx, chapter, spec, segSpec, group, i, len(groups)); err != nil {
			return err
		}
	}
	// A shorter plan than last time leaves parts past the end, which would play after the chapter had finished.
	return s.Store.DeleteRenditionParts(ctx, chapter.ID, segSpec, len(groups))
}

// chapterSegmentedSentences reports whether every sentence already has its segment in this spec.
func chapterSegmentedSentences(sentences []chapterSentence, have map[string]store.Segment, segSpec string) bool {
	for _, sentence := range sentences {
		if _, ok := have[SegmentID(sentence.chunk.Text, segSpec)]; !ok {
			return false
		}
	}
	return true
}

// renderPart asks for one part and stores it with timings into the document and into its own audio.
func (s *Service) renderPart(ctx context.Context, chapter store.Chapter, spec Spec, segSpec string, group []chapterSentence, part, total int) error {
	var parts []chapterPart
	var joined strings.Builder
	for _, s := range group {
		if joined.Len() > 0 {
			joined.WriteByte(' ')
		}
		start := joined.Len()
		joined.WriteString(s.spoken.Text)
		parts = append(parts, chapterPart{start: start, end: joined.Len(), spoken: s.spoken, chunk: s.chunk})
	}

	speaker := s.Speaker.(ChapterSpeaker)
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

	// The id covers the audio and the spec, so the same audio in a later take is its own row and URL while the
	// old take keeps the vault entry it had (D56).
	sum := sha256.New()
	sum.Write(res.Audio)
	sum.Write([]byte(segSpec))
	id := hex.EncodeToString(sum.Sum(nil))
	rel := filepath.Join(AudioDir, RenditionDir, id+".mp3")
	if err := writeFile(filepath.Join(s.DataDir, rel), res.Audio); err != nil {
		return err
	}
	return s.Store.PutRendition(ctx, store.Rendition{
		ID: id, ChapterID: chapter.ID, SpecJSON: segSpec, Part: part,
		PartsTotal: total, AudioPath: rel, Bytes: len(res.Audio), DurationMS: res.DurationMS,
		CostMicros: res.CostMicros,
		SampleRate: res.SampleRate, Channels: res.Channels, TimingJSON: string(timing), TimingKind: "word",
		Engine: res.Engine, Model: res.Model, Voice: res.Voice,
	}, s.now())
}
