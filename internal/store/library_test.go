package store_test

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

var t0 = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// doc builds a two-chapter, three-chunk document whose id and hash derive from name.
func doc(name string) store.NewDocument {
	return store.NewDocument{
		Document: store.Document{
			ID: "d-" + name, Title: name, SourceKind: "paste", Text: "One. Two. Three.",
			TextHash: "hash-" + name, WordCount: 3,
		},
		Chapters: []store.Chapter{
			{ID: "c-" + name + "-0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 10},
			{ID: "c-" + name + "-1", Idx: 1, Title: "B", Level: 1, Start: 10, End: 16},
		},
		Chunks: []store.Chunk{
			{ID: "k-" + name + "-0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "One."},
			{ID: "k-" + name + "-1", Idx: 1, ChapterIdx: 0, Start: 5, End: 9, Text: "Two."},
			{ID: "k-" + name + "-2", Idx: 2, ChapterIdx: 1, Start: 10, End: 16, Text: "Three."},
		},
	}
}

func TestAddingTheSameTextTwiceCreatesNothing(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)

	id, created, err := s.AddDocument(ctx, doc("a"), t0)
	if err != nil || !created || id != "d-a" {
		t.Fatalf("first add = %q, %v, %v; want d-a, true, nil", id, created, err)
	}
	// Same hash, different id and title: the existing document wins and nothing is written.
	again := doc("a")
	again.ID, again.Title = "d-other", "Renamed"
	id, created, err = s.AddDocument(ctx, again, t0.Add(time.Hour))
	if err != nil || created || id != "d-a" {
		t.Fatalf("second add = %q, %v, %v; want d-a, false, nil", id, created, err)
	}

	list, err := s.Documents(ctx, 10, time.Time{}, "")
	if err != nil || len(list) != 1 || list[0].Title != "a" || list[0].Chapters != 2 {
		t.Fatalf("list = %+v, %v; want the one original document with 2 chapters", list, err)
	}
}

func TestADocumentReadsBackWithItsChunksPerChapter(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}

	got, err := s.Document(ctx, "d-a")
	if err != nil || got.Text != "One. Two. Three." || got.WordCount != 3 || !got.CreatedAt.Equal(t0) {
		t.Fatalf("Document = %+v, %v", got, err)
	}
	all, _ := s.Chunks(ctx, "d-a", -1)
	first, _ := s.Chunks(ctx, "d-a", 0)
	second, _ := s.Chunks(ctx, "d-a", 1)
	if len(all) != 3 || len(first) != 2 || len(second) != 1 || second[0].Text != "Three." || second[0].ChapterIdx != 1 {
		t.Errorf("chunks: all %d, chapter 0 %d, chapter 1 %+v", len(all), len(first), second)
	}
	if _, err := s.Document(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a missing document gave %v, want ErrNotFound", err)
	}
}

func TestABadChunkRollsTheWholeDocumentBack(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	bad := doc("a")
	bad.Chunks[2].ChapterIdx = 7

	if _, _, err := s.AddDocument(ctx, bad, t0); err == nil {
		t.Fatal("a chunk in a chapter that does not exist was accepted")
	}
	if _, err := s.Document(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("half a document was left behind: %v", err)
	}
}

func TestDocumentExistsDoesNotReadTheText(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if err := s.DocumentExists(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a document nobody saved = %v, want ErrNotFound", err)
	}
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.DocumentExists(ctx, "d-a"); err != nil {
		t.Errorf("a saved document = %v, want nil", err)
	}
}

func TestListingPagesByKeysetWithoutRepeatsOrGaps(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	for i := range 5 {
		// Two share a timestamp, which is what an offset-based cursor would get wrong.
		at := t0.Add(time.Duration(i/2) * time.Minute)
		if _, _, err := s.AddDocument(ctx, doc(fmt.Sprint(i)), at); err != nil {
			t.Fatal(err)
		}
	}

	var seen []string
	var afterTime time.Time
	afterID := ""
	for range 10 {
		page, err := s.Documents(ctx, 2, afterTime, afterID)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, p := range page {
			seen = append(seen, p.ID)
		}
		last := page[len(page)-1]
		afterTime, afterID = last.CreatedAt, last.ID
	}

	// Newest first; the two that share a timestamp come in id order, and each appears exactly once.
	want := []string{"d-4", "d-2", "d-3", "d-0", "d-1"}
	if !slices.Equal(seen, want) {
		t.Errorf("paged through %v, want %v", seen, want)
	}
}

func TestDeletingADocumentKeepsItsSegments(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutSegment(ctx, store.Segment{ID: "seg1", Text: "One.", TextHash: "x", SpecJSON: "{}", TimingKind: "word"}, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePosition(ctx, "d-a", 1, 0, t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EnqueueJob(ctx, "j1", "d-a", "{}", 3, t0); err != nil {
		t.Fatal(err)
	}

	f, err := s.Footprint(ctx, "d-a")
	if err != nil || f.Chunks != 3 || f.Words != 3 || f.TextBytes != 16 {
		t.Fatalf("Footprint = %+v, %v", f, err)
	}
	if err := s.DeleteDocument(ctx, "d-a"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Segment(ctx, "seg1"); err != nil {
		t.Errorf("the recording was deleted with the document: %v", err)
	}
	if _, err := s.Position(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("position survived its document: %v", err)
	}
	if _, err := s.Job(ctx, "j1"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("job survived its document: %v", err)
	}
	if err := s.DeleteDocument(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting twice gave %v, want ErrNotFound", err)
	}
}

func TestPositionResumesAndRefusesAChunkThatDoesNotExist(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Position(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an unread document has a position: %v", err)
	}

	for _, p := range []struct{ chunk, word int }{{0, 0}, {2, 5}} {
		if err := s.SavePosition(ctx, "d-a", p.chunk, p.word, t0); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Position(ctx, "d-a")
	if err != nil || got.ChunkIdx != 2 || got.WordIdx != 5 {
		t.Fatalf("Position = %+v, %v; want the last save, chunk 2 word 5", got, err)
	}
	if err := s.SavePosition(ctx, "d-a", 99, 0, t0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a position in chunk 99 gave %v, want ErrNotFound", err)
	}
	if err := s.SavePosition(ctx, "nope", 0, 0, t0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a position in a missing document gave %v, want ErrNotFound", err)
	}
}

func TestTheFirstRecordingOfASegmentIsTheOneKept(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	first := store.Segment{ID: "s1", Text: "Hi.", TextHash: "h", SpecJSON: "{}", AudioPath: "audio/aa/first.mp3", Bytes: 10, TimingKind: "word"}
	second := first
	second.AudioPath, second.Bytes = "audio/aa/second.mp3", 99

	created, err := s.PutSegment(ctx, first, t0)
	if err != nil || !created {
		t.Fatalf("first put = %v, %v", created, err)
	}
	created, err = s.PutSegment(ctx, second, t0)
	if err != nil || created {
		t.Fatalf("second put = %v, %v; want it ignored", created, err)
	}
	got, err := s.Segment(ctx, "s1")
	if err != nil || got.AudioPath != "audio/aa/first.mp3" || got.Bytes != 10 {
		t.Errorf("segment = %+v, %v; the first recording must win", got, err)
	}
}

func TestReadingsAnswerForAPageOfDocumentsInOnePass(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	for _, name := range []string{"a", "b"} {
		if _, _, err := s.AddDocument(ctx, doc(name), t0); err != nil {
			t.Fatal(err)
		}
	}
	// One sentence of a is recorded in this voice, one in another, and one never was.
	for _, seg := range []store.Segment{
		{ID: "s1", Text: "One.", TextHash: "h", SpecJSON: `{"voice":"v"}`, DurationMS: 400, TimingKind: "word"},
		{ID: "s2", Text: "Two.", TextHash: "h", SpecJSON: `{"voice":"other"}`, DurationMS: 900, TimingKind: "word"},
	} {
		if _, err := s.PutSegment(ctx, seg, t0); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.Readings(ctx, []string{"d-a", "d-b"}, "m", "v", `{"voice":"v"}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 {
		t.Fatalf("%d readings, want every chunk of both documents", len(got))
	}
	byDoc := map[string][]store.Reading{}
	for _, r := range got {
		byDoc[r.DocID] = append(byDoc[r.DocID], r)
	}
	if n := len(byDoc["d-b"]); n != 3 {
		t.Fatalf("d-b has %d readings, want 3: a document with nothing recorded still has its chunks", n)
	}

	first := byDoc["d-a"][0]
	if !first.Narrated || first.DurationMS != 400 || first.Text != "" {
		t.Errorf("a recorded chunk = %+v, want narrated 400ms and no text read back", first)
	}
	second := byDoc["d-a"][1]
	if second.Narrated || second.Text != "Two." {
		t.Errorf("a chunk recorded in another voice = %+v, want unnoted and its text back", second)
	}
	if third := byDoc["d-a"][2]; third.Narrated || third.Text != "Three." {
		t.Errorf("a chunk nobody recorded = %+v, want unnoted with its text", third)
	}
}

func TestSegmentsAnswersForMoreIDsThanOneQueryCanTake(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	var ids []string
	for i := range 1200 {
		id := fmt.Sprintf("seg-%04d", i)
		ids = append(ids, id)
		if i%2 == 0 {
			if _, err := s.PutSegment(ctx, store.Segment{ID: id, Text: "x", TextHash: "h", SpecJSON: "{}", TimingKind: "word"}, t0); err != nil {
				t.Fatal(err)
			}
		}
	}

	got, err := s.Segments(ctx, ids)

	if err != nil || len(got) != 600 {
		t.Fatalf("got %d segments, %v; want the 600 that exist, the rest simply absent", len(got), err)
	}
	if err := s.MarkPlayed(ctx, ids, t0); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Segment(ctx, "seg-0000"); g.PlayCount != 1 {
		t.Errorf("play count = %d, want 1", g.PlayCount)
	}
}

func TestAnAssemblyIsFoundByItsHashAlone(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	a := store.Assembly{ChapterID: "c-a-0", Hash: "abc", Path: "assemblies/abc.mp3", Bytes: 5}
	for range 2 { // rebuilding the same set is a no-op, not a conflict
		if err := s.PutAssembly(ctx, a, t0); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.AssemblyByHash(ctx, "abc")
	if err != nil || got.Path != "assemblies/abc.mp3" {
		t.Fatalf("AssemblyByHash = %+v, %v", got, err)
	}
	if _, err := s.AssemblyByHash(ctx, "zzz"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an unknown hash gave %v, want ErrNotFound", err)
	}
}

func TestAskingForTheSameNarrationTwiceIsOneJob(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}

	first, created, err := s.EnqueueJob(ctx, "j1", "d-a", `{"voice":"af_heart"}`, 3, t0)
	if err != nil || !created {
		t.Fatalf("first enqueue = %v, %v", created, err)
	}
	again, created, err := s.EnqueueJob(ctx, "j2", "d-a", `{"voice":"af_heart"}`, 3, t0)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("second enqueue = %+v, %v, %v; want the first job back", again, created, err)
	}
	other, created, err := s.EnqueueJob(ctx, "j3", "d-a", `{"voice":"am_adam"}`, 3, t0)
	if err != nil || !created || other.ID != "j3" {
		t.Fatalf("a different voice = %+v, %v, %v; want a new job", other, created, err)
	}

	// Once it has finished, asking again queues a fresh one: the segments make it cheap, and the caller may
	// have deleted the audio.
	if err := s.FinishJob(ctx, "j1", t0); err != nil {
		t.Fatal(err)
	}
	if _, created, _ := s.EnqueueJob(ctx, "j4", "d-a", `{"voice":"af_heart"}`, 3, t0); !created {
		t.Error("a finished job blocked a new request for the same narration")
	}
}

func TestEveryJobIsClaimedByExactlyOneWorker(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	const jobs = 30
	for i := range jobs {
		if _, _, err := s.EnqueueJob(ctx, fmt.Sprintf("j%02d", i), "d-a", fmt.Sprintf(`{"n":%d}`, i), 1, t0.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	var mu sync.Mutex
	claimed := map[string]int{}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for {
				job, ok, err := s.ClaimJob(ctx, t0.Add(time.Hour))
				if err != nil {
					t.Error(err)
					return
				}
				if !ok {
					return
				}
				mu.Lock()
				claimed[job.ID]++
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	if len(claimed) != jobs {
		t.Fatalf("%d jobs claimed, want %d", len(claimed), jobs)
	}
	for id, n := range claimed {
		if n != 1 {
			t.Errorf("job %s was claimed %d times", id, n)
		}
	}
}

func TestClaimsGoOldestFirstAndCountTheAttempt(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"late", "early"} {
		at := t0.Add(time.Duration(1-i) * time.Minute) // "late" is queued first but dated later
		if _, _, err := s.EnqueueJob(ctx, id, "d-a", id, 1, at); err != nil {
			t.Fatal(err)
		}
	}

	job, ok, err := s.ClaimJob(ctx, t0.Add(time.Hour))

	if err != nil || !ok || job.ID != "early" || job.Attempts != 1 || job.State != store.JobRunning {
		t.Fatalf("claim = %+v, %v, %v; want the oldest, running, attempt 1", job, ok, err)
	}
}

func TestAFailureThatIsNotTheRequestsRetriesLaterAndOneThatIsDoesNot(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"retry", "refused"} {
		if _, _, err := s.EnqueueJob(ctx, id, "d-a", id, 1, t0); err != nil {
			t.Fatal(err)
		}
	}
	retry, _, _ := s.ClaimJob(ctx, t0)
	refused, _, _ := s.ClaimJob(ctx, t0)

	if err := s.FailJob(ctx, retry.ID, "both Macs are asleep", t0.Add(time.Minute), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.FailJob(ctx, refused.ID, "voice nope is not cached", time.Time{}, t0); err != nil {
		t.Fatal(err)
	}

	if _, ok, _ := s.ClaimJob(ctx, t0.Add(30*time.Second)); ok {
		t.Error("a job was claimed before its retry time")
	}
	got, ok, err := s.ClaimJob(ctx, t0.Add(time.Minute))
	if err != nil || !ok || got.ID != retry.ID || got.Attempts != 2 || got.LastError != "both Macs are asleep" {
		t.Fatalf("retry claim = %+v, %v, %v; want the same job, attempt 2, its reason kept", got, ok, err)
	}
	failed, err := s.Job(ctx, refused.ID)
	if err != nil || failed.State != store.JobFailed || failed.FinishedAt.IsZero() {
		t.Errorf("refused job = %+v, %v; want failed for good", failed, err)
	}
	if _, ok, _ := s.ClaimJob(ctx, t0.Add(time.Hour)); ok {
		t.Error("a failed job was claimed again")
	}
}

func TestInterruptedJobsGoBackInTheQueueAtStart(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if _, _, err := s.EnqueueJob(ctx, id, "d-a", id, 1, t0); err != nil {
			t.Fatal(err)
		}
	}
	running, _, _ := s.ClaimJob(ctx, t0)
	if _, _, err := s.ClaimJob(ctx, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishJob(ctx, running.ID, t0); err != nil {
		t.Fatal(err)
	}

	n, err := s.RequeueRunning(ctx)

	if err != nil || n != 1 {
		t.Fatalf("requeued %d, %v; want exactly the one still running", n, err)
	}
	if done, _ := s.Job(ctx, running.ID); done.State != store.JobDone {
		t.Errorf("a finished job was requeued: %+v", done)
	}
}

func TestProgressIsRecorded(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EnqueueJob(ctx, "j", "d-a", "{}", 3, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetJobProgress(ctx, "j", 2, 3); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Job(ctx, "j")
	jobs, _ := s.JobsForDocument(ctx, "d-a")
	if got.Done != 2 || got.Total != 3 || len(jobs) != 1 {
		t.Errorf("job = %+v, listed %d", got, len(jobs))
	}
}

func rendition() store.Rendition {
	return store.Rendition{
		ID: "r-1", ChapterID: "c-a-0", SpecJSON: `{"model":"kokoro-82m","voice":"af_heart"}`,
		Part: 0, PartsTotal: 1,
		AudioPath: "audio/renditions/r-1.mp3", Bytes: 4096, DurationMS: 2000, SampleRate: 24000,
		Channels: 1, TimingJSON: `[{"Start":0,"End":3,"StartMS":0,"EndMS":100,"Chunk":0,"Index":0}]`,
		TimingKind: "word", Engine: "kokoro", Model: "kokoro-82m", Voice: "af_heart",
	}
}

func TestARenditionIsFoundByItsVoiceAndByItsAudio(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRendition(ctx, rendition(), t0); err != nil {
		t.Fatal(err)
	}

	byVoice, err := s.Renditions(ctx, "c-a-0", `{"model":"kokoro-82m","voice":"af_heart"}`)
	if err != nil || len(byVoice) != 1 || byVoice[0].DurationMS != 2000 ||
		byVoice[0].AudioPath != "audio/renditions/r-1.mp3" {
		t.Fatalf("by voice = %+v, %v", byVoice, err)
	}
	byID, err := s.RenditionByID(ctx, "r-1")
	if err != nil || byID.ChapterID != "c-a-0" {
		t.Fatalf("by id = %+v, %v", byID, err)
	}
	none, err := s.Renditions(ctx, "c-a-1", "nope")
	if err != nil || len(none) != 0 {
		t.Errorf("a chapter with no rendition gave %+v, %v; want nothing", none, err)
	}
}

func TestARenditionIsReplacedNotAccumulated(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRendition(ctx, rendition(), t0); err != nil {
		t.Fatal(err)
	}
	again := rendition()
	again.ID, again.Bytes, again.DurationMS = "r-2", 8192, 4000
	if err := s.PutRendition(ctx, again, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	got, err := s.Renditions(ctx, "c-a-0", rendition().SpecJSON)
	if err != nil || len(got) != 1 || got[0].ID != "r-2" || got[0].DurationMS != 4000 {
		t.Fatalf("rendition = %+v, %v; want the newer recording", got, err)
	}
}

func TestRenditionDurationsNameTheChapterAndItsLength(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, doc("b"), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRendition(ctx, rendition(), t0); err != nil {
		t.Fatal(err)
	}

	got, err := s.RenditionDurations(ctx, []string{"d-a", "d-b"}, "m", "v", rendition().SpecJSON)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].DocID != "d-a" || got[0].ChapterIdx != 0 || got[0].DurationMS != 2000 {
		t.Fatalf("durations = %+v", got)
	}
	if _, err := s.RenditionDurations(ctx, []string{"d-a"}, "m", "v", "another-voice"); err != nil {
		t.Fatalf("a voice with no recordings failed: %v", err)
	}
}

func TestRenditionPartsComeBackInOrderAndStaleOnesGo(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	spec := rendition().SpecJSON

	second := rendition()
	second.ID, second.Part, second.PartsTotal, second.DurationMS = "r-2", 1, 2, 3000
	if err := s.PutRendition(ctx, second, t0); err != nil {
		t.Fatal(err)
	}
	first := rendition()
	first.Part, first.PartsTotal, first.DurationMS = 0, 2, 2000
	if err := s.PutRendition(ctx, first, t0); err != nil {
		t.Fatal(err)
	}

	parts, err := s.Renditions(ctx, "c-a-0", spec)
	if err != nil || len(parts) != 2 || parts[0].Part != 0 || parts[1].Part != 1 {
		t.Fatalf("parts = %+v, %v; want them in order", parts, err)
	}
	durations, err := s.RenditionDurations(ctx, []string{"d-a"}, "m", "v", spec)
	if err != nil || len(durations) != 1 || durations[0].DurationMS != 5000 {
		t.Fatalf("durations = %+v, %v; want the parts added together", durations, err)
	}

	if err := s.DeleteRenditionParts(ctx, "c-a-0", spec, 1); err != nil {
		t.Fatal(err)
	}
	left, _ := s.Renditions(ctx, "c-a-0", spec)
	if len(left) != 1 || left[0].Part != 0 {
		t.Errorf("after removing from part 1: %+v", left)
	}
}

func TestARenditionWithNoPlanIsOnePart(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	r := rendition()
	r.PartsTotal = 0
	if err := s.PutRendition(ctx, r, t0); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Renditions(ctx, "c-a-0", r.SpecJSON)
	if len(got) != 1 || got[0].PartsTotal != 1 {
		t.Errorf("stored %+v, want one part of one", got)
	}
}

func TestSpendIsSummedPerBookAndPerChapter(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	for _, name := range []string{"a", "b"} {
		if _, _, err := s.AddDocument(ctx, doc(name), t0); err != nil {
			t.Fatal(err)
		}
	}
	first := rendition()
	first.CostMicros = 33_000
	second := rendition()
	second.ID, second.ChapterID, second.CostMicros = "r-2", "c-a-1", 12_000
	// Another voice costs money too, and the book's bill is about the money, not the entry that took it.
	third := rendition()
	third.ID, third.SpecJSON, third.CostMicros = "r-3", `{"model":"kokoro-82m","voice":"am_onyx"}`, 5_000
	for _, r := range []store.Rendition{first, second, third} {
		if err := s.PutRendition(ctx, r, t0); err != nil {
			t.Fatal(err)
		}
	}

	byDoc, err := s.SpentBy(ctx, []string{"d-a", "d-b"})
	if err != nil {
		t.Fatal(err)
	}
	if byDoc["d-a"] != 50_000 {
		t.Errorf("d-a spent %d micros, want 50000", byDoc["d-a"])
	}
	if micros, ok := byDoc["d-b"]; ok && micros != 0 {
		t.Errorf("d-b spent %d micros, want nothing", micros)
	}

	byChapter, err := s.SpentByChapter(ctx, "d-a")
	if err != nil {
		t.Fatal(err)
	}
	if byChapter[0] != 38_000 || byChapter[1] != 12_000 || len(byChapter) != 2 {
		t.Errorf("by chapter = %v, want {0:38000, 1:12000}", byChapter)
	}
}

func TestReRecordingAChapterReplacesWhatItCost(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	first := rendition()
	first.CostMicros = 40_000
	if err := s.PutRendition(ctx, first, t0); err != nil {
		t.Fatal(err)
	}
	// The price changed, and the part was recorded again: the row is the recording, so the newer bill is the
	// one kept rather than added to the old one.
	again := rendition()
	again.ID, again.CostMicros = "r-2", 45_000
	if err := s.PutRendition(ctx, again, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	spent, err := s.SpentBy(ctx, []string{"d-a"})
	if err != nil {
		t.Fatal(err)
	}
	if spent["d-a"] != 45_000 {
		t.Errorf("d-a spent %d micros, want 45000", spent["d-a"])
	}
	parts, err := s.Renditions(ctx, "c-a-0", first.SpecJSON)
	if err != nil || len(parts) != 1 || parts[0].CostMicros != 45_000 {
		t.Fatalf("rendition = %+v, %v; want the newer bill on the row", parts, err)
	}
}

func TestBookmarksRoundTripInDocumentOrderAndDeleteWithTheirDocument(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}

	// Made out of order, on two chapters and the same sentence twice.
	made := []struct {
		id          string
		chunk, word int
		at          time.Time
	}{
		{"b2", 2, 0, t0.Add(2 * time.Minute)},
		{"b1", 1, 3, t0.Add(time.Minute)},
		{"b0", 0, 1, t0},
	}
	for _, m := range made {
		if _, err := s.AddBookmark(ctx, m.id, "d-a", m.chunk, m.word, "", m.at); err != nil {
			t.Fatalf("add %s: %v", m.id, err)
		}
	}

	list, err := s.Bookmarks(ctx, "d-a")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	var chapters []int
	for _, b := range list {
		ids = append(ids, b.ID)
		chapters = append(chapters, b.ChapterIdx)
	}
	if !slices.Equal(ids, []string{"b0", "b1", "b2"}) {
		t.Errorf("bookmark order = %v, want sentence order b0, b1, b2", ids)
	}
	if !slices.Equal(chapters, []int{0, 0, 1}) {
		t.Errorf("chapters = %v, want each sentence's chapter", chapters)
	}

	// A sentence the document does not have is refused the way a position is.
	if _, err := s.AddBookmark(ctx, "bx", "d-a", 9, 0, "", t0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a missing sentence gave %v, want ErrNotFound", err)
	}

	if err := s.DeleteDocument(ctx, "d-a"); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Bookmarks(ctx, "d-a"); err != nil || len(list) != 0 {
		t.Errorf("bookmarks after deleting the document = %v, %v; want none", list, err)
	}
	if err := s.DeleteBookmark(ctx, "b0"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting a bookmark twice gave %v, want ErrNotFound", err)
	}
}

func TestACancelledJobIsNeverClaimedAndTheNextAskIsANewJob(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	stopped, _, err := s.EnqueueJob(ctx, "stopped", "d-a", "{}", 3, t0)
	if err != nil {
		t.Fatal(err)
	}
	running, _, _ := s.ClaimJob(ctx, t0)
	if err = s.SetJobProgress(ctx, running.ID, 1, 3); err != nil {
		t.Fatal(err)
	}

	cancelled, err := s.CancelJob(ctx, running.ID, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	if cancelled.State != store.JobCancelled || cancelled.FinishedAt.IsZero() {
		t.Fatalf("cancelled job = %+v, want a terminal state with a finish time", cancelled)
	}
	// A stop is not an attempt, and the progress it reached is kept: it says how much was recorded.
	if cancelled.Attempts != running.Attempts || cancelled.Done != 1 {
		t.Errorf("cancelled job = %+v, want attempt %d and done 1", cancelled, running.Attempts)
	}
	if claim, ok, _ := s.ClaimJob(ctx, t0.Add(time.Hour)); ok && claim.ID == stopped.ID {
		t.Error("a cancelled job was claimed again")
	}

	// Asking for the same narration again is a new job, not the stopped one: nothing it recorded is spent twice.
	fresh, created, err := s.EnqueueJob(ctx, "fresh", "d-a", "{}", 3, t0.Add(time.Minute))
	if err != nil || !created || fresh.ID != "fresh" {
		t.Fatalf("a repeat ask = %+v, created %v, %v; want a new job", fresh, created, err)
	}
}

func TestCancellingTwiceCostsNothingAndAFinishedJobIsRefused(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}

	_, err := s.CancelJob(ctx, "nobody", t0)
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("cancelling an unknown job gave %v, want ErrNotFound", err)
	}

	for _, id := range []string{"twice", "done", "failed"} {
		if _, _, enqErr := s.EnqueueJob(ctx, id, "d-a", id, 1, t0); enqErr != nil {
			t.Fatal(enqErr)
		}
	}
	if _, err = s.CancelJob(ctx, "twice", t0); err != nil {
		t.Fatal(err)
	}
	again, err := s.CancelJob(ctx, "twice", t0)
	if err != nil || again.State != store.JobCancelled {
		t.Fatalf("cancelling twice = %+v, %v; want the same cancelled job", again, err)
	}

	done, _, _ := s.ClaimJob(ctx, t0)
	if err := s.FinishJob(ctx, done.ID, t0); err != nil {
		t.Fatal(err)
	}
	if job, err := s.CancelJob(ctx, done.ID, t0); !errors.Is(err, store.ErrJobEnded) || job.State != store.JobDone {
		t.Errorf("cancelling a finished job = %+v, %v; want ErrJobEnded and the job unaffected", job, err)
	}

	failed, _, _ := s.ClaimJob(ctx, t0)
	if err := s.FailJob(ctx, failed.ID, "nope", time.Time{}, t0); err != nil {
		t.Fatal(err)
	}
	if job, err := s.CancelJob(ctx, failed.ID, t0); !errors.Is(err, store.ErrJobEnded) || job.State != store.JobFailed {
		t.Errorf("cancelling a failed job = %+v, %v; want ErrJobEnded and the job unaffected", job, err)
	}
}

func TestStoppingAJobClearsTheReasonAnEarlierAttemptLeft(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EnqueueJob(ctx, "retrier", "d-a", "{}", 2, t0); err != nil {
		t.Fatal(err)
	}
	job, _, _ := s.ClaimJob(ctx, t0)
	if err := s.FailJob(ctx, job.ID, "both Macs are asleep", t0.Add(time.Minute), t0); err != nil {
		t.Fatal(err)
	}
	if queued, _ := s.Job(ctx, "retrier"); queued.LastError == "" || queued.State != store.JobQueued {
		t.Fatalf("after a retry = %+v, want it queued with the reason of the attempt", queued)
	}

	stopped, err := s.CancelJob(ctx, "retrier", t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	// She stopped this one, so there is nothing to report: the old reason would say it failed.
	if stopped.State != store.JobCancelled || stopped.LastError != "" {
		t.Errorf("stopped job = %+v, want cancelled with no reason", stopped)
	}
}

func TestActiveJobsAreOnlyTheOnesStillToCome(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	// Queens first, so the oldest is the one the queue hands out and the one this test finishes.
	for i, id := range []string{"queued", "running", "finished"} {
		if _, _, err := s.EnqueueJob(ctx, id, "d-a", id, 1, t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	claimed, ok, err := s.ClaimJob(ctx, t0.Add(time.Hour))
	if err != nil || !ok {
		t.Fatalf("claim = %v, %v", ok, err)
	}
	if err = s.FinishJob(ctx, claimed.ID, t0); err != nil {
		t.Fatal(err)
	}

	active, err := s.ActiveJobsForDocument(ctx, "d-a")
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, j := range active {
		ids = append(ids, j.ID)
	}
	if len(active) != 2 || slices.Contains(ids, claimed.ID) {
		t.Fatalf("active jobs = %v, want the two still waiting and not the finished one", ids)
	}
	// Newest first, so a player that adopts the first one adopts the most recent request.
	if !slices.Equal(ids, []string{"finished", "running"}) {
		t.Errorf("active jobs = %v, want newest first: finished, running", ids)
	}
	// The full list still has all three, which is what created_at review and the document's voice read.
	if all, err := s.JobsForDocument(ctx, "d-a"); err != nil || len(all) != 3 {
		t.Errorf("all jobs = %d, %v; want 3", len(all), err)
	}
	if none, err := s.ActiveJobsForDocument(ctx, "d-nobody"); err != nil || len(none) != 0 {
		t.Errorf("a document nobody narrated = %v, %v; want none", none, err)
	}
}

func TestActiveJobsOfTheLibraryAreEveryBooksAndNewestFirst(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	for _, id := range []string{"a", "b"} {
		if _, _, err := s.AddDocument(ctx, doc(id), t0); err != nil {
			t.Fatal(err)
		}
	}
	// Oldest first in the queue: the first is claimed and finished, so it must be left out.
	for i, j := range []struct{ id, doc string }{{"finished", "d-a"}, {"older", "d-a"}, {"newest", "d-b"}} {
		if _, _, err := s.EnqueueJob(ctx, j.id, j.doc, j.id, 1, t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	claimed, ok, err := s.ClaimJob(ctx, t0.Add(time.Hour))
	if err != nil || !ok || claimed.ID != "finished" {
		t.Fatalf("claim = %q, %v, %v; want the oldest", claimed.ID, ok, err)
	}
	if err = s.FinishJob(ctx, claimed.ID, t0); err != nil {
		t.Fatal(err)
	}

	got, err := s.ActiveJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, j := range got {
		ids = append(ids, j.ID+"@"+j.DocID)
	}
	if want := []string{"newest@d-b", "older@d-a"}; !slices.Equal(ids, want) {
		t.Errorf("active jobs = %v, want %v: both books, newest first, the finished one left out", ids, want)
	}

	quiet, _ := open(t)
	if none, err := quiet.ActiveJobs(ctx); err != nil || len(none) != 0 {
		t.Errorf("a quiet library = %v, %v; want none", none, err)
	}
}

// TestAnOriginIsKeptOnTheRowAndInTheList is the happy route: the app that sent a document is stored with it,
// normalised, returned on the document and on the list row, and not changed by a repeated save or a reparse.
func TestAnOriginIsKeptOnTheRowAndInTheList(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	sent := withSource("a", []byte("file"))
	sent.Origin = " HARBOR "
	if _, _, err := s.AddDocument(ctx, sent, t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, doc("b"), t0); err != nil { // added in Glimmer
		t.Fatal(err)
	}

	got, err := s.Document(ctx, "d-a")
	if err != nil || got.Origin != "harbor" {
		t.Fatalf("document origin = %q, %v; want harbor kept and lowercased", got.Origin, err)
	}
	list, err := s.Documents(ctx, 10, time.Time{}, "")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]string{}
	for _, sm := range list {
		byID[sm.ID] = sm.Origin
	}
	if byID["d-a"] != "harbor" || byID["d-b"] != "" {
		t.Errorf("list origins = %v, want harbor and none", byID)
	}

	// The same text from another app returns the existing document and keeps the first origin.
	again := doc("a")
	again.ID = "d-other"
	again.Origin = "ink"
	id, created, err := s.AddDocument(ctx, again, t0.Add(time.Hour))
	if err != nil || created || id != "d-a" {
		t.Fatalf("second add = %q, %v, %v; want the existing document", id, created, err)
	}
	if d, _ := s.Document(ctx, "d-a"); d.Origin != "harbor" {
		t.Errorf("origin after a repeated save = %q, want harbor", d.Origin)
	}

	// A reparse replaces the text, not who sent it.
	rep := reparsed("a", "Uno.", "hash-a-origin",
		[]store.Chapter{{ID: "d-a:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 4}},
		[]store.Chunk{{ID: "d-a:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "Uno."}})
	if _, err := s.Reparse(ctx, "d-a", rep, t0); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Document(ctx, "d-a"); d.Origin != "harbor" {
		t.Errorf("origin after a reparse = %q, want harbor", d.Origin)
	}
}

// TestDocumentsWithoutOriginListsAndSetsByHand is the operator's route for documents that landed before the
// field existed, and its refusal of a wrong id.
func TestDocumentsWithoutOriginListsAndSetsByHand(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	sent := doc("a")
	sent.Origin = "harbor"
	if _, _, err := s.AddDocument(ctx, sent, t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, doc("b"), t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	missing, err := s.DocumentsWithoutOrigin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0].ID != "d-b" || missing[0].Title != "b" || !missing[0].CreatedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("missing origins = %+v, want only d-b with its title and added time", missing)
	}

	if err := s.SetOrigin(ctx, "d-b", " Ink "); err != nil {
		t.Fatalf("SetOrigin: %v", err)
	}
	if d, _ := s.Document(ctx, "d-b"); d.Origin != "ink" {
		t.Errorf("origin after SetOrigin = %q, want ink", d.Origin)
	}
	if again, _ := s.DocumentsWithoutOrigin(ctx); len(again) != 0 {
		t.Errorf("documents still missing an origin = %+v, want none", again)
	}

	if err := s.SetOrigin(ctx, "no-such-doc", "harbor"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetOrigin on a missing document = %v, want ErrNotFound", err)
	}
}

func TestAnAuthorIsKeptListedAndFilledInByAReparse(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	nd := withSource("a", []byte("file"))
	nd.Author = "Dan Simmons"
	if _, _, err := s.AddDocument(ctx, nd, t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, withSource("b", []byte("file")), t0); err != nil { // names nobody
		t.Fatal(err)
	}
	got, err := s.Document(ctx, "d-a")
	if err != nil || got.Author != "Dan Simmons" {
		t.Fatalf("document = %+v, %v; want the author kept", got, err)
	}
	list, err := s.Documents(ctx, 10, time.Time{}, "")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]string{}
	for _, sm := range list {
		byID[sm.ID] = sm.Author
	}
	if byID["d-a"] != "Dan Simmons" || byID["d-b"] != "" {
		t.Errorf("list authors = %v, want Dan Simmons and none", byID)
	}

	// A reparse that finds an author gives the row one, and one that names nobody leaves what it had.
	again := func(name, author string) store.NewDocument {
		nd := reparsed(name, "Uno.", "hash-"+name+"-"+author,
			[]store.Chapter{{ID: "d-" + name + ":c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 4}},
			[]store.Chunk{{ID: "d-" + name + ":0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "Uno."}})
		nd.Author = author
		return nd
	}
	if _, err := s.Reparse(ctx, "d-b", again("b", "Ursula Le Guin"), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reparse(ctx, "d-a", again("a", ""), t0); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"d-a": "Dan Simmons", "d-b": "Ursula Le Guin"} {
		if d, _ := s.Document(ctx, id); d.Author != want {
			t.Errorf("%s author after a reparse = %q, want %q", id, d.Author, want)
		}
	}
}
