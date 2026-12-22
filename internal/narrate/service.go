package narrate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/text"
	"github.com/AutumnsGrove/glimmer/internal/voice"
)

// Speaker is the voice chain as the pipeline sees it. *voice.Chain is one; a test passes a fake.
type Speaker interface {
	Speak(ctx context.Context, req voice.Request) (voice.Result, error)
	Serves(model string) bool
}

// Fetcher is the vault as the pipeline sees it: the read-only view of the audio bucket that brings a cold
// recording back when the working set on this box has evicted it (PLAN.md, "The vault"). *vault.Client is one;
// a test passes a fake, and nil means no vault is configured.
type Fetcher interface {
	Fetch(ctx context.Context, key string) (io.ReadCloser, error)
}

// Concurrency is the intake's "two jobs at once": a phone reading while the laptop queues.
const Concurrency = 2

// The retry policy for a failure that is the voice boxes' and not the request's. A job that cannot be
// narrated after this many tries is failed for good with its last reason, because "both Macs have been off
// for an hour" is something a person should look at.
const (
	maxAttempts  = 8
	retryBase    = 30 * time.Second
	retryCeiling = 10 * time.Minute
	idlePoll     = 2 * time.Second
)

// Directories inside the data directory. Audio is a working set and the vault is R2 (PLAN.md, "The vault");
// assemblies are a cache that can be deleted whole.
const (
	AudioDir     = "audio"
	AssemblyDir  = "assemblies"
	audioDirMode = 0o700
	audioMode    = 0o600
)

// Config is what a Service is built from.
type Config struct {
	Store   *store.Store
	Speaker Speaker
	// Vault is the read-only view of the audio bucket. Nil when none is configured: a missing recording is then
	// the 503 it has always been, and nothing tries to fetch it.
	Vault   Fetcher
	DataDir string
	Logger  *slog.Logger
	// Now and NewID are seams for tests. The zero values are the clock and crypto/rand.
	Now   func() time.Time
	NewID func() string
}

// Service is the pipeline.
type Service struct {
	Config

	wake   chan struct{}
	flight flight
	// cancels is the stop switch of every job this process is running, so a cancel stops the job at its next
	// sentence instead of mid-render. A job no worker here holds (queued, or left running by a previous
	// process) is stopped by its state alone, because ClaimJob only takes queued jobs.
	cancels map[string]context.CancelFunc
	mu      sync.Mutex
}

// New returns a Service. Run starts its workers.
func New(cfg Config) *Service {
	return &Service{Config: cfg, wake: make(chan struct{}, Concurrency), cancels: map[string]context.CancelFunc{}}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) newID() string {
	if s.NewID != nil {
		return s.NewID()
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.New(slog.DiscardHandler)
}

// Kick tells an idle worker there is something to do. It never blocks and never loses a wake-up that
// matters: a worker also polls, so a missed kick costs seconds, not a stuck queue.
func (s *Service) Kick() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run requeues whatever a previous process left running, starts the workers and returns when ctx is
// cancelled and they have stopped. Call it once.
func (s *Service) Run(ctx context.Context) error {
	n, err := s.Store.RequeueRunning(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		s.log().Info("requeued jobs a previous run left running", "jobs", n)
	}

	var wg sync.WaitGroup
	for range Concurrency {
		wg.Go(func() { s.work(ctx) })
	}
	wg.Wait()
	return ctx.Err()
}

// SweepTemps removes the temp files a previous process left half-written, under the assemblies cache and the
// audio tree both. Each join and each cold fetch builds its own temp beside its destination so two requests
// cannot collide on one, which also means a process killed mid-write (every update sends SIGTERM) leaves its
// temp behind. A temp under data/audio is the worse of the two: the nightly backup copies that tree to the
// vault, where audio is never pruned, so it would be uploaded and kept forever.
//
// Call it once at startup, before any listener opens: a request in flight is also writing temps under these
// trees, and sweeping one of those would fail the request that owns it.
func (s *Service) SweepTemps() {
	removed := 0
	for _, sub := range []string{AssemblyDir, AudioDir} {
		dir := filepath.Join(s.DataDir, sub)
		// Rooted at the directory, so a name the walk returns can never resolve outside it.
		root, err := os.OpenRoot(dir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				s.log().Warn("could not look for half-written audio files", "dir", dir, "error", err)
			}
			continue
		}
		err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".tmp") {
				return nil
			}
			if rmErr := root.Remove(name); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				s.log().Warn("could not remove a half-written audio file", "file", name, "dir", dir, "error", rmErr)
				return nil
			}
			removed++
			return nil
		})
		if closeErr := root.Close(); closeErr != nil {
			s.log().Warn("could not close the temp-sweep handle", "dir", dir, "error", closeErr)
		}
		if err != nil {
			s.log().Warn("could not look for half-written audio files", "dir", dir, "error", err)
		}
	}
	if removed > 0 {
		s.log().Info("removed half-written audio files a previous run left", "files", removed)
	}
}

func (s *Service) work(ctx context.Context) {
	for ctx.Err() == nil {
		job, ok, err := s.Store.ClaimJob(ctx, s.now())
		if err != nil {
			if ctx.Err() == nil {
				s.log().Error("claim failed", "error", err)
			}
		}
		if err == nil && ok {
			s.handle(ctx, job)
			continue
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-time.After(idlePoll):
		}
	}
}

// handle runs one claimed job under its own context, so a cancel stops this job and nothing else, and records
// how it ended.
func (s *Service) handle(ctx context.Context, job store.Job) {
	jobCtx, stop := context.WithCancel(ctx)
	s.track(job.ID, stop)
	defer func() {
		s.untrack(job.ID)
		stop()
	}()

	// A cancel that landed between the claim and the switch being registered has already written the state, and
	// nothing would stop the run below, so the state is re-read once before any sentence is spent.
	if current, err := s.Store.Job(jobCtx, job.ID); err == nil && current.State != store.JobRunning {
		s.log().Info("narration was stopped before it started", "job", job.ID, "state", current.State)
		return
	}

	s.finish(ctx, jobCtx, job, s.run(jobCtx, job))
}

func (s *Service) track(id string, stop context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancels[id] = stop
}

func (s *Service) untrack(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cancels, id)
}

// Cancel stops a job she asked to stop, between sentences rather than mid-render. The state is written first,
// which is what stops a job no worker of this process is holding; the context is what stops one that is.
//
// A stopped job is not a failed one: nothing is retried, the attempt counter is left alone, and every sentence
// already recorded stays in the vault, so asking for the same narration again spends nothing on them.
func (s *Service) Cancel(ctx context.Context, id string) (store.Job, error) {
	job, err := s.Store.CancelJob(ctx, id, s.now())
	if err != nil {
		return job, err
	}
	s.mu.Lock()
	stop := s.cancels[id]
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
	return job, nil
}

// finish records how a run ended. A cancelled context leaves the job running on purpose: the next start
// requeues it, and nothing it finished is lost.
func (s *Service) finish(ctx, jobCtx context.Context, job store.Job, err error) {
	// The shutdown that stopped the run must not stop the note about it.
	record := context.WithoutCancel(ctx)
	switch {
	case err == nil:
		if recErr := s.Store.FinishJob(record, job.ID, s.now()); recErr != nil {
			s.log().Error("could not finish job", "job", job.ID, "error", recErr)
		}
		s.log().Info("narration finished", "job", job.ID, "doc", job.DocID)
	case ctx.Err() != nil:
		s.log().Info("narration interrupted", "job", job.ID)
	case jobCtx.Err() != nil:
		// Her stop, already recorded by Cancel, and not a failure to retry.
		s.log().Info("narration stopped", "job", job.ID, "doc", job.DocID)
	case errors.Is(err, voice.ErrRejected) || errors.Is(err, ErrInvalid) || job.Attempts >= maxAttempts:
		if recErr := s.Store.FailJob(record, job.ID, err.Error(), time.Time{}, s.now()); recErr != nil {
			s.log().Error("could not record failure", "job", job.ID, "error", recErr)
		}
		s.log().Error("narration failed", "job", job.ID, "doc", job.DocID, "attempts", job.Attempts, "error", err)
	default:
		retryAt := s.now().Add(backoff(job.Attempts))
		if recErr := s.Store.FailJob(record, job.ID, err.Error(), retryAt, s.now()); recErr != nil {
			s.log().Error("could not record retry", "job", job.ID, "error", recErr)
		}
		s.log().Warn("narration will retry", "job", job.ID, "attempts", job.Attempts, "at", retryAt, "error", err)
	}
}

func backoff(attempts int) time.Duration {
	d := retryBase << max(attempts-1, 0)
	if d <= 0 || d > retryCeiling {
		return retryCeiling
	}
	return d
}

// run narrates one job: every speakable chunk of its document that has no segment yet, in order. Chunks that
// already have one, from this job's last run or from another document, cost nothing. A chapter that has been
// re-narrated is on its own take spec (D56); a fresh job writes the next take of one chapter and only makes it
// current once the whole take is recorded.
func (s *Service) run(ctx context.Context, job store.Job) error {
	spec, err := ParseSpec(job.SpecJSON)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	chunks, err := s.Store.Chunks(ctx, job.DocID, spec.Chapter)
	if err != nil {
		return err
	}

	defaultSpec := SegmentSpecJSON(spec.Model, spec.Voice)
	specs := func(int) string { return defaultSpec }
	var freshChapter store.Chapter
	var freshTake int
	if spec.Fresh {
		if spec.Chapter < 0 {
			return fmt.Errorf("%w: a fresh take needs one chapter", ErrInvalid)
		}
		freshChapters, fetchErr := s.Store.Chapters(ctx, job.DocID)
		if fetchErr != nil {
			return fetchErr
		}
		if spec.Chapter >= len(freshChapters) {
			return fmt.Errorf("%w: chapter %d is not in the document", ErrInvalid, spec.Chapter+1)
		}
		freshChapter = freshChapters[spec.Chapter]
		current, _, takeErr := s.Store.ChapterTake(ctx, freshChapter.ID, spec.Model, spec.Voice)
		if takeErr != nil {
			return takeErr
		}
		freshTake = current + 1
		target := SegmentSpecWithTakeJSON(spec.Model, spec.Voice, freshTake)
		specs = func(int) string { return target }
	} else {
		overrides, overrideErr := s.Store.ChapterSpecOverrides(ctx, job.DocID, spec.Model, spec.Voice)
		if overrideErr != nil {
			return overrideErr
		}
		if len(overrides) > 0 {
			specs = func(idx int) string {
				if stored, ok := overrides[idx]; ok {
					return stored
				}
				return defaultSpec
			}
		}
	}

	var todo []store.Chunk
	var ids []string
	for _, k := range chunks {
		if Speakable(k.Text) {
			todo = append(todo, k)
			ids = append(ids, SegmentID(k.Text, specs(k.ChapterIdx)))
		}
	}
	have, err := s.Store.Segments(ctx, ids)
	if err != nil {
		return err
	}

	// Progress counts positions in the chapter, cached or freshly narrated, so a repeated sentence counts once
	// for each place it appears. Starting at the number of distinct segments under-reports a chapter that repeats
	// itself, and a finished job would read "2 of 3", which the player draws as a bar that never fills.
	done := 0
	total := len(todo)
	if progressErr := s.Store.SetJobProgress(ctx, job.ID, done, total); progressErr != nil {
		return progressErr
	}

	// A whole-chapter entry can only be asked for a chapter, so the runner needs the chapter rows before it
	// knows whether that path is even open. One cheap query, and only when the chain has such an entry.
	chapterSpeaker, canChapter := s.Speaker.(ChapterSpeaker)
	canChapter = canChapter && chapterSpeaker.CanSpeakChapter(spec.Model)
	if spec.Route == RoutePaid {
		if runErr := s.runPaid(ctx, job, spec, todo, have, total, specs); runErr != nil {
			return runErr
		}
		return s.commitFreshTake(ctx, job, spec, freshChapter, freshTake)
	}
	covered := map[int]bool{}
	var chapters []store.Chapter
	if canChapter || spec.Fresh {
		chapters, err = s.Store.Chapters(ctx, job.DocID)
		if err != nil {
			return err
		}
		if canChapter {
			// Chapters already recorded whole cost nothing and must not be rendered sentence by sentence: the
			// audio she has already paid for is the one the player is reading.
			for _, k := range todo {
				if covered[k.ChapterIdx] || k.ChapterIdx >= len(chapters) {
					continue
				}
				existing, found := s.Store.Renditions(ctx, chapters[k.ChapterIdx].ID, specs(k.ChapterIdx))
				if found != nil {
					return fmt.Errorf("read chapter %d renditions of %q: %w", k.ChapterIdx+1, job.DocID, found)
				}
				if recordedWhole(existing) {
					covered[k.ChapterIdx] = true
				}
			}
		}
	}

	for i, k := range todo {
		if covered[k.ChapterIdx] {
			continue
		}
		if _, ok := have[ids[i]]; ok {
			continue
		}
		segSpec := specs(k.ChapterIdx)
		err := s.flight.do(ctx, ids[i], func() error { return s.render(ctx, k, spec, segSpec, ids[i]) })
		if err == nil {
			done = i + 1
			if progressErr := s.Store.SetJobProgress(ctx, job.ID, done, total); progressErr != nil {
				return progressErr
			}
			continue
		}
		// Every voice box has gone away. If the chain has an entry that records a chapter whole, the chapter is
		// recorded once through it instead of failing a book that she is waiting to read (D15, D35).
		if !errors.Is(err, voice.ErrNoVoice) || !canChapter || k.ChapterIdx >= len(chapters) {
			return fmt.Errorf("sentence %d of %q: %w", k.Idx+1, job.DocID, err)
		}
		if cerr := s.renderChapter(ctx, chapters[k.ChapterIdx], speakableIn(todo, k.ChapterIdx), spec, segSpec); cerr != nil {
			return fmt.Errorf("chapter %d of %q: %w", k.ChapterIdx+1, job.DocID, cerr)
		}
		covered[k.ChapterIdx] = true
	}
	// The last positions may all have been cached or recorded whole, so the loop can end below the total.
	if err := s.Store.SetJobProgress(ctx, job.ID, total, total); err != nil {
		return err
	}
	return s.commitFreshTake(ctx, job, spec, freshChapter, freshTake)
}

// commitFreshTake makes the take a fresh job just finished the one that plays. Nothing is recorded for a job
// that was not asked for a fresh take; a failed or stopped job never reaches this, so the old take stays.
func (s *Service) commitFreshTake(ctx context.Context, job store.Job, spec Spec, chapter store.Chapter, take int) error {
	if !spec.Fresh {
		return nil
	}
	target := SegmentSpecWithTakeJSON(spec.Model, spec.Voice, take)
	if err := s.Store.SetChapterTake(ctx, chapter.ID, spec.Model, spec.Voice, take, target); err != nil {
		return fmt.Errorf("record the take of chapter %d of %q: %w", spec.Chapter+1, job.DocID, err)
	}
	return nil
}

// speakableIn is the chunks of one chapter, in order: what a whole-chapter render has to read.
func speakableIn(todo []store.Chunk, chapter int) []store.Chunk {
	var out []store.Chunk
	for _, k := range todo {
		if k.ChapterIdx == chapter {
			out = append(out, k)
		}
	}
	return out
}

// render makes one segment: speak the chunk, map the engine's word offsets back to the canonical text, write
// the audio, and only then record the row, so a row never points at a file that is not there.
func (s *Service) render(ctx context.Context, k store.Chunk, spec Spec, segSpec, id string) error {
	// Another job may have made it while this one waited its turn in the flight.
	if _, err := s.Store.Segment(ctx, id); err == nil {
		return nil
	}

	spoken := text.Speak(k.Text)
	res, err := s.Speaker.Speak(ctx, voice.Request{Text: spoken.Text, Model: spec.Model, Voice: spec.Voice})
	if err != nil {
		return err
	}
	words, err := canonicalWords(spoken, res.Words, len(k.Text))
	if err != nil {
		return fmt.Errorf("map the voice box's words back to the text: %w", err)
	}
	timing, _ := json.Marshal(words)

	rel := filepath.Join(AudioDir, id[:2], id+".mp3")
	if err = writeFile(filepath.Join(s.DataDir, rel), res.Audio); err != nil {
		return err
	}
	_, err = s.Store.PutSegment(ctx, store.Segment{
		ID: id, Text: k.Text, TextHash: Hash(k.Text), SpecJSON: segSpec, AudioPath: rel,
		Bytes: len(res.Audio), DurationMS: res.DurationMS, SampleRate: res.SampleRate,
		Bitrate: res.BitrateKbps, TimingJSON: string(timing), TimingKind: "word",
	}, s.now())
	return err
}

// Timing is one word of a segment: byte offsets into the chunk's canonical text, and milliseconds into the
// segment's audio.
type Timing [4]int

// canonicalWords maps the engine's words, which are offsets into the spoken text, back to offsets into the
// chunk's canonical text. Two spoken words can come from one canonical word ("e.g." is "for example"), and
// two words that land on overlapping canonical text are merged into one, so what is stored never overlaps.
func canonicalWords(spoken text.Spoken, words []voice.Word, chunkLen int) ([]Timing, error) {
	out := make([]Timing, 0, len(words))
	for _, w := range words {
		span, ok := spoken.Canonical(text.Span{Start: w.Start, End: w.End})
		if !ok || span.Start < 0 || span.End > chunkLen || span.End <= span.Start {
			return nil, fmt.Errorf("word %d..%d has no place in the text", w.Start, w.End)
		}
		if n := len(out); n > 0 && span.Start < out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], span.End)
			out[n-1][3] = max(out[n-1][3], w.EndMS)
			continue
		}
		out = append(out, Timing{span.Start, span.End, w.StartMS, w.EndMS})
	}
	if len(out) == 0 {
		return nil, errors.New("no words survived the mapping")
	}
	return out, nil
}

// writeFile writes through a temporary name and renames, so a crash leaves either the whole file or none.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), audioDirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, audioMode); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("move %s into place: %w", path, err)
	}
	return nil
}

// flight runs one function per key at a time, and lets a second caller for the same key wait for the first
// and share its outcome. Two jobs over the same sentence then spend once.
type flight struct {
	mu    sync.Mutex
	calls map[string]*call
}

type call struct {
	done chan struct{}
	err  error
}

func (f *flight) do(ctx context.Context, key string, fn func() error) error {
	for {
		f.mu.Lock()
		if f.calls == nil {
			f.calls = map[string]*call{}
		}
		if c, ok := f.calls[key]; ok {
			f.mu.Unlock()
			<-c.done
			// The call this one waited on can have been cancelled for its own reason, by her stop or by a
			// shutdown, and that says nothing about this caller, whose context is alive. It goes round again
			// rather than returning the outcome, so that it takes its turn as an equal: running the function
			// here would leave the key unwatched and let a third caller render the same sentence alongside it.
			if c.err != nil && ctx.Err() == nil && errors.Is(c.err, context.Canceled) {
				continue
			}
			return c.err
		}
		c := &call{done: make(chan struct{})}
		f.calls[key] = c
		f.mu.Unlock()

		c.err = fn()

		f.mu.Lock()
		delete(f.calls, key)
		f.mu.Unlock()
		close(c.done)
		return c.err
	}
}

// Narrate queues a narration of a document, or returns the job already waiting or running for the same
// request. A request for something already narrated still returns a job; it finishes at once, having found
// every sentence in the vault, and spends nothing.
func (s *Service) Narrate(ctx context.Context, docID string, spec Spec) (store.Job, bool, error) {
	if !s.Speaker.Serves(spec.Model) {
		return store.Job{}, false, fmt.Errorf("%w: no voice box is configured for model %q", ErrInvalid, spec.Model)
	}
	if spec.Route == RoutePaid {
		chapterSpeaker, ok := s.Speaker.(ChapterSpeaker)
		if !ok || !chapterSpeaker.CanSpeakChapter(spec.Model) {
			return store.Job{}, false, fmt.Errorf("%w: no paid voice is configured for model %q", ErrInvalid, spec.Model)
		}
	}
	if spec.Fresh && spec.Chapter < 0 {
		return store.Job{}, false, fmt.Errorf("%w: re-narrating needs one chapter", ErrInvalid)
	}
	chunks, err := s.Store.Chunks(ctx, docID, spec.Chapter)
	if err != nil {
		return store.Job{}, false, err
	}
	if len(chunks) == 0 {
		if _, docErr := s.Store.Document(ctx, docID); docErr != nil {
			return store.Job{}, false, docErr
		}
		return store.Job{}, false, fmt.Errorf("%w: chapter %d has no text", ErrInvalid, spec.Chapter)
	}
	speakable := 0
	for _, k := range chunks {
		if Speakable(k.Text) {
			speakable++
		}
	}
	job, created, err := s.Store.EnqueueJob(ctx, s.newID(), docID, spec.JSON(), speakable, s.now())
	if err != nil {
		return store.Job{}, false, err
	}
	if created {
		s.Kick()
	}
	return job, created, nil
}
