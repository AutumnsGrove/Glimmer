package narrate

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/voice"
)

// asleepBox is a sentence entry whose probe never answers: a Mac with its lid closed.
type asleepBox struct{}

func (asleepBox) Name() string  { return "air" }
func (asleepBox) Model() string { return DefaultModel }
func (asleepBox) Capability() voice.Capability {
	return voice.Capability{Timings: "word", Granularity: voice.GranularitySentence}
}
func (asleepBox) Probe(context.Context) error { return errors.New("connection refused") }
func (asleepBox) Speak(context.Context, voice.Request) (voice.Result, error) {
	return voice.Result{}, errors.New("asleep")
}

// noVoiceBox is an awake box that does not have the chosen voice cached: it answers, but with a 404.
type noVoiceBox struct{}

func (noVoiceBox) Name() string  { return "air" }
func (noVoiceBox) Model() string { return DefaultModel }
func (noVoiceBox) Capability() voice.Capability {
	return voice.Capability{Timings: "word", Granularity: voice.GranularitySentence}
}
func (noVoiceBox) Probe(context.Context) error { return nil }
func (noVoiceBox) Speak(context.Context, voice.Request) (voice.Result, error) {
	return voice.Result{}, voice.Unavailable("voice %q is not cached", "af_nicole")
}

// paidEntry is a chapter entry shaped like OpenRouter: it asks for a probe deadline longer than the
// tailnet's 500 ms and needs that budget to answer.
type paidEntry struct {
	mu    sync.Mutex
	calls int
}

func (p *paidEntry) Name() string  { return "paid" }
func (p *paidEntry) Model() string { return DefaultModel }
func (p *paidEntry) Capability() voice.Capability {
	return voice.Capability{Timings: "word", CostPerAudioHourUSD: 0.054, Granularity: voice.GranularityChapter}
}
func (p *paidEntry) ProbeTimeout() time.Duration { return 2 * time.Second }
func (p *paidEntry) Probe(ctx context.Context) error {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) < time.Second {
		return errors.New("probe deadline too short")
	}
	return nil
}

func (p *paidEntry) Speak(_ context.Context, req voice.Request) (voice.Result, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	var words []voice.Word
	at := 0
	for i := 0; i < len(req.Text); {
		for i < len(req.Text) && req.Text[i] == ' ' {
			i++
		}
		j := i
		for j < len(req.Text) && req.Text[j] != ' ' {
			j++
		}
		if j > i {
			words = append(words, voice.Word{Start: i, End: j, StartMS: at, EndMS: at + 100})
			at += 100
		}
		i = j
	}
	return voice.Result{
		Audio: []byte("paid:" + req.Text), Words: words, Engine: "kokoro", Model: req.Model, Voice: req.Voice,
		SampleRate: 24000, Channels: 1, DurationMS: at, Source: p.Name(),
	}, nil
}

func (p *paidEntry) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// This is the seam the unit tests could not see: the real chain, the pipeline and the store together. Every
// sentence entry is asleep, the paid entry gets its own probe budget, and the chapter is stored whole.
func TestTheRealChainRecordsAChapterThroughThePaidEntryWhenTheBoxIsAsleep(t *testing.T) {
	paid := &paidEntry{}
	chain := voice.NewChain([]voice.Driver{asleepBox{}, paid}, voice.Options{ProbeTimeout: 50 * time.Millisecond})
	r := newRigWith(t, chain)
	r.start(t)

	doc := r.add(t, story)
	job, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	done := r.await(t, job.ID, store.JobDone, store.JobFailed)
	if done.State != store.JobDone {
		t.Fatalf("job = %+v, want it done through the paid entry", done)
	}
	if paid.callCount() != 1 {
		t.Errorf("the paid entry was asked %d time(s), want one chapter request", paid.callCount())
	}

	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	stored, err := r.store.Renditions(t.Context(), chapters[0].ID, SegmentSpecJSON(DefaultModel, DefaultVoice))
	if err != nil || len(stored) != 1 {
		t.Fatalf("renditions = %v, %v; want the chapter stored whole", stored, err)
	}
	if stored[0].CostMicros == 0 {
		t.Error("a paid recording was stored with no cost")
	}

	tl, err := r.svc.Timeline(t.Context(), doc.ID, 0, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if tl.AudioKind != AudioRendition || !tl.Ready() || len(tl.Words) == 0 {
		t.Fatalf("timeline = %+v, want a ready rendition with words", tl)
	}
	for _, w := range tl.Words {
		if w.Start < 0 || w.End > len(doc.Text) || w.End <= w.Start {
			t.Fatalf("word %d..%d is outside the document (%d bytes)", w.Start, w.End, len(doc.Text))
		}
	}
}

// A box that is awake but lacks the voice must not fail the job: the paid entry can speak it.
func TestAVoiceTheAwakeBoxDoesNotHaveFallsThroughToThePaidEntry(t *testing.T) {
	paid := &paidEntry{}
	chain := voice.NewChain([]voice.Driver{noVoiceBox{}, paid}, voice.Options{})
	r := newRigWith(t, chain)
	r.start(t)

	doc := r.add(t, story)
	spec := Spec{Model: DefaultModel, Voice: "af_nicole", Chapter: AllChapters}
	job, _, err := r.svc.Narrate(t.Context(), doc.ID, spec)
	if err != nil {
		t.Fatal(err)
	}
	done := r.await(t, job.ID, store.JobDone, store.JobFailed)
	if done.State != store.JobDone {
		t.Fatalf("job = %+v, want it done through the paid entry", done)
	}
	if paid.callCount() != 1 {
		t.Errorf("the paid entry was asked %d time(s), want one chapter request", paid.callCount())
	}
	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	stored, err := r.store.Renditions(t.Context(), chapters[0].ID, SegmentSpecJSON(DefaultModel, "af_nicole"))
	if err != nil || len(stored) != 1 {
		t.Fatalf("renditions = %v, %v; want the chapter stored whole", stored, err)
	}
}
