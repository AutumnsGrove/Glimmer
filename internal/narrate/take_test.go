package narrate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/voice"
)

func TestAFreshTakeRecordsTheChapterAgainAndLeavesTheOldAudio(t *testing.T) {
	r := newRig(t)
	r.start(t)
	doc := r.add(t, story)

	job, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if done := r.await(t, job.ID, store.JobDone, store.JobFailed); done.State != store.JobDone {
		t.Fatalf("first job = %+v", done)
	}
	before, err := r.svc.Timeline(t.Context(), doc.ID, 0, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	chapters, err := r.store.Chapters(t.Context(), doc.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	chunks, err := r.store.Chunks(t.Context(), doc.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	oldIDs := map[string]bool{}
	for _, k := range chunks {
		if Speakable(k.Text) {
			oldIDs[SegmentID(k.Text, SegmentSpecJSON(DefaultModel, DefaultVoice))] = true
		}
	}
	callsBefore := len(r.voice.spoken())

	fresh := defaultSpec
	fresh.Chapter = 0
	fresh.Fresh = true
	job2, _, err := r.svc.Narrate(t.Context(), doc.ID, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if done := r.await(t, job2.ID, store.JobDone, store.JobFailed); done.State != store.JobDone {
		t.Fatalf("fresh job = %+v", done)
	}

	after, err := r.svc.Timeline(t.Context(), doc.ID, 0, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if !after.Ready() || after.Audio == "" || after.Audio == before.Audio {
		t.Errorf("timeline after fresh take = audio %q ready %v, before %q", after.Audio, after.Ready(), before.Audio)
	}
	if calls := len(r.voice.spoken()) - callsBefore; calls != len(oldIDs) {
		t.Errorf("fresh take made %d synthesis calls, want one per sentence (%d)", calls, len(oldIDs))
	}
	for id := range oldIDs {
		if _, segErr := r.store.Segment(t.Context(), id); segErr != nil {
			t.Errorf("the old segment %s was removed: %v", id[:12], segErr)
		}
	}
	take, stored, err := r.store.ChapterTake(t.Context(), chapters[0].ID, DefaultModel, DefaultVoice)
	if err != nil || take != 1 || stored != SegmentSpecWithTakeJSON(DefaultModel, DefaultVoice, 1) {
		t.Errorf("chapter take = %d %q, %v; want take 1", take, stored, err)
	}
	one, err := r.svc.Narration(t.Context(), doc.ID, defaultSpec)
	if err != nil || !one.Complete() {
		t.Errorf("narration after fresh take = %+v, %v; want complete", one, err)
	}
}

func TestAFreshTakeThatFailsLeavesTheOldTakePlaying(t *testing.T) {
	r := newRig(t)
	r.start(t)
	doc := r.add(t, story)

	job, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if done := r.await(t, job.ID, store.JobDone, store.JobFailed); done.State != store.JobDone {
		t.Fatalf("first job = %+v", done)
	}
	before, err := r.svc.Timeline(t.Context(), doc.ID, 0, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}

	// The fresh job fails on the first sentence; the chapter waits for its retry and must still play its old take.
	r.voice.mu.Lock()
	r.voice.hook = func(context.Context, int, voice.Request) error { return errors.New("voice box failed") }
	r.voice.mu.Unlock()
	fresh := defaultSpec
	fresh.Chapter = 0
	fresh.Fresh = true
	job2, _, err := r.svc.Narrate(t.Context(), doc.ID, fresh)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		cur, jobErr := r.store.Job(t.Context(), job2.ID)
		if jobErr != nil {
			t.Fatal(jobErr)
		}
		if cur.Attempts > 0 && cur.State == store.JobQueued {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fresh job never failed its first attempt: %+v", cur)
		}
		time.Sleep(5 * time.Millisecond)
	}
	after, err := r.svc.Timeline(t.Context(), doc.ID, 0, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	if after.Audio != before.Audio || !after.Ready() {
		t.Errorf("a failed fresh take changed what plays: audio %q, before %q", after.Audio, before.Audio)
	}
}
