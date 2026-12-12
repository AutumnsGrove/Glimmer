package narrate

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AutumnsGrove/vesper/internal/store"
	"github.com/AutumnsGrove/vesper/internal/text"
	"github.com/AutumnsGrove/vesper/internal/voice"
)

// chapterVoice is a Speaker that can also record a whole chapter, like the paid fallback. It counts the
// chapter requests so a test can prove the expensive path was taken once and not per sentence.
type chapterVoice struct {
	*fakeVoice
	chapterErr   error
	chapterCalls int
	chapterText  []string
	mu           sync.Mutex
}

func (c *chapterVoice) CanSpeakChapter(string) bool { return true }

func (c *chapterVoice) SpeakChapter(ctx context.Context, req voice.Request) (voice.Result, error) {
	c.mu.Lock()
	c.chapterCalls++
	c.chapterText = append(c.chapterText, req.Text)
	err := c.chapterErr
	c.mu.Unlock()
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
	rend, err := r.store.Rendition(t.Context(), chapters[0].ID, SegmentSpecJSON(DefaultModel, DefaultVoice))
	if err != nil {
		t.Fatalf("no rendition was stored: %v", err)
	}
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
