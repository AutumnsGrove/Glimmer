package narrate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/text"
	"github.com/AutumnsGrove/glimmer/internal/voice"
)

// chapterVoice is a Speaker that can also record a whole chapter, like the paid fallback. It counts the
// chapter requests so a test can prove the expensive path was taken once and not per sentence.
type chapterVoice struct {
	*fakeVoice
	chapterErr    error
	chapterCalls  int
	chapterText   []string
	beforeChapter func() error
	mu            sync.Mutex
}

func (c *chapterVoice) CanSpeakChapter(string) bool { return true }

func (c *chapterVoice) SpeakChapter(ctx context.Context, req voice.Request) (voice.Result, error) {
	c.mu.Lock()
	c.chapterCalls++
	c.chapterText = append(c.chapterText, req.Text)
	err := c.chapterErr
	before := c.beforeChapter
	c.mu.Unlock()
	if before != nil {
		if hookErr := before(); hookErr != nil {
			return voice.Result{}, hookErr
		}
	}
	if err != nil {
		return voice.Result{}, err
	}
	return c.Speak(ctx, req)
}

func (c *chapterVoice) chapters() (int, []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.chapterCalls, append([]string(nil), c.chapterText...)
}

func TestEveryBoxAsleepRecordsTheChapterWhole(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	// The first sentence finds every box asleep; the chapter request that follows is the fallback and answers.
	v.hook = func(_ context.Context, n int, _ voice.Request) error {
		if n == 0 {
			return voice.ErrNoVoice
		}
		return nil
	}
	r := newRigWith(t, v)
	r.start(t)

	doc := r.add(t, story)
	job, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	done := r.await(t, job.ID, store.JobDone)

	if done.Done != done.Total || done.Total == 0 {
		t.Errorf("progress = %d of %d, want the whole chapter", done.Done, done.Total)
	}
	calls, texts := v.chapters()
	if calls != 1 {
		t.Fatalf("the chapter was recorded %d times, want once", calls)
	}
	// The one request carries every sentence of the chapter, not the sentence that failed.
	for _, sentence := range []string{"curb", "bus", "ran"} {
		if !strings.Contains(texts[0], sentence) {
			t.Errorf("the chapter request is missing %q: %q", sentence, texts[0])
		}
	}

	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := r.store.Renditions(t.Context(), chapters[0].ID, SegmentSpecJSON(DefaultModel, DefaultVoice))
	if err != nil || len(stored) == 0 {
		t.Fatalf("no rendition was stored: %v", err)
	}
	rend := stored[0]
	if rend.DurationMS <= 0 || rend.Bytes == 0 || len(rend.TimingJSON) == 0 {
		t.Errorf("rendition = %+v", rend)
	}

	tl, err := r.svc.Timeline(t.Context(), doc.ID, 0, Spec{Model: DefaultModel, Voice: DefaultVoice})
	if err != nil {
		t.Fatal(err)
	}
	if tl.AudioKind != AudioRendition || tl.Audio != rend.ID {
		t.Errorf("timeline serves %q %q, want the rendition", tl.AudioKind, tl.Audio)
	}
	if !tl.Ready() || tl.DurationMS != rend.DurationMS {
		t.Errorf("timeline = %d of %d, %d ms", tl.Narrated, tl.Chunks, tl.DurationMS)
	}
	if len(tl.Words) == 0 {
		t.Fatal("the rendition has no word times")
	}
	for _, w := range tl.Words {
		if w.Start < 0 || w.End > len(doc.Text) || w.End <= w.Start {
			t.Fatalf("word %d..%d is outside the document (%d bytes)", w.Start, w.End, len(doc.Text))
		}
		if w.EndMS < w.StartMS {
			t.Fatalf("word %d..%d ends before it starts", w.StartMS, w.EndMS)
		}
	}

	one, err := r.svc.Narration(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if !one.Complete() || one.DurationMS != rend.DurationMS {
		t.Errorf("narration = %+v, want complete with the rendition's length", one)
	}
}

func TestAChapterRecordedWholeIsNotRecordedAgain(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	// The first sentence finds every box asleep; the chapter request that follows is the fallback and answers.
	v.hook = func(_ context.Context, n int, _ voice.Request) error {
		if n == 0 {
			return voice.ErrNoVoice
		}
		return nil
	}
	r := newRigWith(t, v)
	r.start(t)

	doc := r.add(t, story)
	first, _, _ := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	r.await(t, first.ID, store.JobDone)

	second, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	r.await(t, second.ID, store.JobDone)

	if calls, _ := v.chapters(); calls != 1 {
		t.Errorf("the chapter was recorded %d times; a stored rendition should cost nothing", calls)
	}
}

func TestAFallbackFailureIsRetriedWithItsReason(t *testing.T) {
	boom := errors.New("the paid provider is down")
	v := &chapterVoice{fakeVoice: &fakeVoice{}, chapterErr: boom}
	v.hook = func(_ context.Context, n int, _ voice.Request) error {
		if n == 0 {
			return voice.ErrNoVoice
		}
		return nil
	}
	r := newRigWith(t, v)
	r.start(t)

	doc := r.add(t, story)
	job, _, _ := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)

	// A provider being down is the network's fault, not the request's, so the job is retried rather than
	// failed for good, and the retry carries the reason.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, err := r.store.Job(t.Context(), job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got.LastError, boom.Error()) {
			if got.State != store.JobQueued && got.State != store.JobRunning {
				t.Errorf("state = %q, want a retry", got.State)
			}
			if !got.NotBefore.After(got.CreatedAt) {
				t.Errorf("retry at %v, not after the attempt at %v", got.NotBefore, got.CreatedAt)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the fallback's failure was never recorded")
}

func TestChapterWordsFindEachSentenceInItsOwnPlace(t *testing.T) {
	first := store.Chunk{ID: "k0", Idx: 0, Start: 100, Text: "One two."}
	second := store.Chunk{ID: "k1", Idx: 1, Start: 200, Text: "Three."}
	joined := "One two. Three."
	parts := []chapterPart{
		{start: 0, end: 8, spoken: text.Speak(first.Text), chunk: first},
		{start: 9, end: 15, spoken: text.Speak(second.Text), chunk: second},
	}
	words, err := chapterWords(parts, []voice.Word{
		{Start: 0, End: 3, StartMS: 0, EndMS: 100},
		{Start: 4, End: 7, StartMS: 100, EndMS: 200},
		{Start: 9, End: 14, StartMS: 200, EndMS: 300},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 3 {
		t.Fatalf("words = %+v", words)
	}
	if words[0].Start != 100 || words[1].Start != 104 || words[2].Start != 200 {
		t.Errorf("offsets = %d, %d, %d; want 100, 104, 200", words[0].Start, words[1].Start, words[2].Start)
	}
	if words[2].Chunk != 1 || words[2].Index != 0 {
		t.Errorf("last word at chunk %d index %d, want 1, 0", words[2].Chunk, words[2].Index)
	}
	if joined != "One two. Three." {
		t.Fatalf("the test's own joined text is not what it says")
	}
}

func TestAMisreadPaidAnswerFailsOnceInsteadOfBuyingTheChapterAgain(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}, chapterErr: voice.Rejected("openrouter.ai: the words do not appear in the text")}
	v.hook = func(_ context.Context, n int, _ voice.Request) error {
		if n == 0 {
			return voice.ErrNoVoice
		}
		return nil
	}
	r := newRigWith(t, v)
	r.start(t)

	doc := r.add(t, story)
	job, _, _ := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	failed := r.await(t, job.ID, store.JobFailed)

	if failed.Attempts != 1 {
		t.Errorf("attempts = %d, want one: a billed answer that cannot be read must not be bought again", failed.Attempts)
	}
	if !strings.Contains(failed.LastError, "do not appear") {
		t.Errorf("reason = %q, want the provider's misread answer", failed.LastError)
	}
	if calls, _ := v.chapters(); calls != 1 {
		t.Errorf("the chapter was recorded %d times, want once", calls)
	}
}

// longText is comfortably more than one paid request: about 21,000 characters of ordinary sentences.
// Each sentence is numbered, so no two parts hold the same text and so the same audio.
var longText = func() string {
	var b strings.Builder
	for i := range 400 {
		fmt.Fprintf(&b, "The curb was wet and bus %d was already pulling away. ", i)
	}
	return b.String()
}()

func TestPackSentencesFillsRequestsWithoutSplittingSentences(t *testing.T) {
	sentences := []chapterSentence{
		{spoken: text.Speak("One two three."), chunk: store.Chunk{ID: "k0"}},
		{spoken: text.Speak("Four five six."), chunk: store.Chunk{ID: "k1"}},
		{spoken: text.Speak("Seven eight nine."), chunk: store.Chunk{ID: "k2"}},
	}
	groups := packSentences(sentences, 14) // exactly one sentence each, no room for the space
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want one per sentence when each is near the budget", len(groups))
	}
	for i, g := range groups {
		if len(g) != 1 || g[0].chunk.ID != sentences[i].chunk.ID {
			t.Errorf("group %d = %+v, want the sentence in order", i, g)
		}
	}

	if one := packSentences(sentences, maxChapterRequest); len(one) != 1 {
		t.Errorf("a chapter that fits was split into %d requests", len(one))
	}
	oversized := []chapterSentence{{spoken: text.Speak(strings.Repeat("word ", 40)), chunk: store.Chunk{ID: "big"}}}
	if got := packSentences(oversized, 10); len(got) != 1 || len(got[0]) != 1 {
		t.Errorf("an oversized sentence = %+v, want a request of its own", got)
	}
}

func TestALongChapterIsRecordedInPartsWithOneTimeline(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	r := newRigWith(t, v)

	doc := r.add(t, longText)
	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	chunks, err := r.store.Chunks(t.Context(), doc.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{Model: DefaultModel, Voice: DefaultVoice}
	if renderErr := r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice)); renderErr != nil {
		t.Fatal(renderErr)
	}

	calls, texts := v.chapters()
	if calls < 2 {
		t.Fatalf("the chapter was recorded in %d request(s); it does not fit one", calls)
	}
	for _, text := range texts {
		if len(text) > maxChapterRequest {
			t.Errorf("a request carried %d characters, past the %d budget", len(text), maxChapterRequest)
		}
	}

	stored, err := r.store.Renditions(t.Context(), chapters[0].ID, SegmentSpecJSON(DefaultModel, DefaultVoice))
	if err != nil || len(stored) != calls {
		t.Fatalf("stored %d part(s), %v; want one per request", len(stored), err)
	}
	for i, part := range stored {
		if part.Part != i || part.PartsTotal != calls {
			t.Errorf("part %d = %+v, want part %d of %d", i, part, i, calls)
		}
	}

	tl, err := r.svc.Timeline(t.Context(), doc.ID, 0, Spec{Model: DefaultModel, Voice: DefaultVoice})
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Parts) != calls || !tl.Ready() {
		t.Fatalf("timeline has %d part(s), ready = %v", len(tl.Parts), tl.Ready())
	}
	if tl.AudioKind != AudioRendition || tl.Audio != stored[0].ID {
		t.Errorf("timeline serves %q %q, want the first part", tl.AudioKind, tl.Audio)
	}
	total := 0
	for _, p := range tl.Parts {
		total += p.DurationMS
	}
	if tl.DurationMS != total {
		t.Errorf("chapter duration %d, parts add to %d", tl.DurationMS, total)
	}
	// The words are continuous across the parts: the second part starts where the first ended, so one clock
	// drives the highlight for the whole chapter.
	for i, w := range tl.Words {
		if i == 0 {
			continue
		}
		if w.StartMS < tl.Words[i-1].StartMS || w.Start < tl.Words[i-1].Start {
			t.Fatalf("word %d goes backwards at %d ms", i, w.StartMS)
		}
		if w.StartMS >= tl.DurationMS {
			t.Fatalf("word %d at %d ms is past the chapter's %d", i, w.StartMS, tl.DurationMS)
		}
	}
}

func TestARetryAfterAFailedPartBuysOnlyTheMissingPart(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	// Fail the second request, then answer normally: the first part is stored and must not be asked for again.
	var chapterCalls int
	failNext := true
	v.hook = func(_ context.Context, _ int, _ voice.Request) error { return nil }
	v.beforeChapter = func() error {
		chapterCalls++
		if chapterCalls == 2 && failNext {
			failNext = false
			return errors.New("the provider dropped the connection")
		}
		return nil
	}
	r := newRigWith(t, v)

	doc := r.add(t, longText)
	chapters, _ := r.store.Chapters(t.Context(), doc.ID)
	chunks, err := r.store.Chunks(t.Context(), doc.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{Model: DefaultModel, Voice: DefaultVoice}

	if err := r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice)); err == nil {
		t.Fatal("a failed part did not fail the render")
	}
	first, _ := r.store.Renditions(t.Context(), chapters[0].ID, SegmentSpecJSON(DefaultModel, DefaultVoice))
	if len(first) != 1 {
		t.Fatalf("stored %d part(s) after a failure, want the one that succeeded", len(first))
	}

	callsBefore := chapterCalls
	if err := r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice)); err != nil {
		t.Fatal(err)
	}
	total := len(mustRenditions(t, r, chapters[0].ID))
	if got := chapterCalls - callsBefore; got != total-1 {
		t.Errorf("the retry made %d request(s) for %d part(s); the stored part was bought again", got, total)
	}
}

func mustRenditions(t *testing.T, r *rig, chapterID string) []store.Rendition {
	t.Helper()
	stored, err := r.store.Renditions(t.Context(), chapterID, SegmentSpecJSON(DefaultModel, DefaultVoice))
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestRecordedWholeNeedsEveryPartFromTheFirst(t *testing.T) {
	for name, parts := range map[string][]store.Rendition{
		"none":            nil,
		"one of two":      {{Part: 0, PartsTotal: 2}},
		"a gap":           {{Part: 0, PartsTotal: 3}, {Part: 2, PartsTotal: 3}},
		"out of order":    {{Part: 1, PartsTotal: 2}, {Part: 0, PartsTotal: 2}},
		"all of two":      {{Part: 0, PartsTotal: 2}, {Part: 1, PartsTotal: 2}},
		"more than plans": {{Part: 0, PartsTotal: 1}, {Part: 1, PartsTotal: 1}},
	} {
		want := name == "all of two"
		if got := recordedWhole(parts); got != want {
			t.Errorf("%s: recordedWhole = %v, want %v", name, got, want)
		}
	}
}

func TestAPartialRenditionIsNotServedAsAChapter(t *testing.T) {
	r := newRig(t)
	doc := r.add(t, story)
	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	// Part one of two: what a failure part-way through leaves behind.
	if putErr := r.store.PutRendition(t.Context(), store.Rendition{
		ID:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ChapterID: chapters[0].ID, SpecJSON: SegmentSpecJSON(DefaultModel, DefaultVoice),
		Part: 0, PartsTotal: 2, AudioPath: "audio/renditions/a.mp3", Bytes: 4, DurationMS: 400,
		TimingJSON: `[{"Start":0,"End":3,"StartMS":0,"EndMS":100,"Chunk":0,"Index":0}]`, TimingKind: "word",
	}, time.Now()); putErr != nil {
		t.Fatal(putErr)
	}

	tl, err := r.svc.Timeline(t.Context(), doc.ID, 0, Spec{Model: DefaultModel, Voice: DefaultVoice})
	if err != nil {
		t.Fatal(err)
	}
	if tl.Audio != "" || tl.AudioKind != "" || len(tl.Parts) != 0 {
		t.Errorf("a partial recording is served as audio: %+v", tl)
	}
	if tl.Ready() {
		t.Error("a chapter missing its end reads as ready")
	}

	one, err := r.svc.Narration(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if one.Complete() {
		t.Errorf("narration = %+v, want incomplete while a part is missing", one)
	}
}

func TestAPartCutFromDifferentSentencesIsNotReused(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	r := newRigWith(t, v)

	doc := r.add(t, longText)
	chapters, _ := r.store.Chapters(t.Context(), doc.ID)
	chunks, err := r.store.Chunks(t.Context(), doc.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{Model: DefaultModel, Voice: DefaultVoice}
	if err := r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice)); err != nil {
		t.Fatal(err)
	}
	calls, _ := v.chapters()
	if calls < 2 {
		t.Fatalf("the chapter was recorded in %d request(s); the test needs more than one", calls)
	}

	// The same total, but the first part's words belong to a sentence it never read, as a changed budget would
	// leave behind. It has to be recorded again rather than served.
	segSpec := SegmentSpecJSON(spec.Model, spec.Voice)
	stored, _ := r.store.Renditions(t.Context(), chapters[0].ID, segSpec)
	bogus := stored[0]
	bogus.TimingJSON = `[{"Start":0,"End":1,"StartMS":0,"EndMS":100,"Chunk":9999,"Index":0}]`
	if err := r.store.PutRendition(t.Context(), bogus, time.Now()); err != nil {
		t.Fatal(err)
	}

	if err := r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice)); err != nil {
		t.Fatal(err)
	}
	after, _ := v.chapters()
	if after != calls+1 {
		t.Errorf("the re-render made %d request(s), want exactly the one mismatched part", after-calls)
	}
	stored, _ = r.store.Renditions(t.Context(), chapters[0].ID, segSpec)
	first, _, ok := timingChunks(stored[0].TimingJSON)
	if !ok || first == 9999 {
		t.Errorf("the mismatched part's timings were kept: %+v", stored[0].TimingJSON)
	}
}

func TestTwoChapterRendersAtOnceBuyTheChapterOnce(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	var mu sync.Mutex
	speaking := 0
	first := make(chan struct{})
	release := make(chan struct{})
	v.beforeChapter = func() error {
		mu.Lock()
		speaking++
		n := speaking
		mu.Unlock()
		if n == 1 {
			close(first)
			<-release
		}
		return nil
	}
	r := newRigWith(t, v)
	doc := r.add(t, story)
	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	chunks, err := r.store.Chunks(t.Context(), doc.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{Model: DefaultModel, Voice: DefaultVoice}

	errs := make(chan error, 2)
	go func() {
		errs <- r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice))
	}()
	<-first
	go func() {
		errs <- r.svc.renderChapter(t.Context(), chapters[0], chunks, spec, SegmentSpecJSON(spec.Model, spec.Voice))
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	got := speaking
	mu.Unlock()
	if got != 1 {
		t.Errorf("the chapter was spoken %d times, want one", got)
	}
}

func TestAChapterFinishedFromSegmentsIsNotBoughtByThePaidPath(t *testing.T) {
	v := &chapterVoice{fakeVoice: &fakeVoice{}}
	r := newRigWith(t, v)
	r.start(t)
	doc := r.add(t, story)
	job, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if done := r.await(t, job.ID, store.JobDone, store.JobFailed); done.State != store.JobDone {
		t.Fatalf("job = %+v", done)
	}
	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	chunks, err := r.store.Chunks(t.Context(), doc.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.renderChapter(t.Context(), chapters[0], chunks, Spec{Model: DefaultModel, Voice: DefaultVoice}, SegmentSpecJSON(DefaultModel, DefaultVoice)); err != nil {
		t.Fatal(err)
	}
	if calls, _ := v.chapters(); calls != 0 {
		t.Errorf("a chapter already finished from segments was bought %d time(s)", calls)
	}
}
