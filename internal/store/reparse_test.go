package store_test

import (
	"errors"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

// reparsed is a replacement for doc(name) with new text, chapters and sentences, built under the same id.
func reparsed(name, text, hash string, chapters []store.Chapter, chunks []store.Chunk) store.NewDocument {
	return store.NewDocument{
		Document: store.Document{ID: "d-" + name, Title: "ignored", SourceKind: "epub", Text: text, TextHash: hash, WordCount: len(text)},
		Chapters: chapters, Chunks: chunks,
	}
}

func TestAChunkerOnlyChangeKeepsTheTextAndTheMarksAndReplacesTheSentences(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	old := withSource("a", []byte("file"))
	if _, _, err := s.AddDocument(ctx, old, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePosition(ctx, "d-a", 1, 0, t0); err != nil {
		t.Fatal(err)
	}

	// The same text, cut into two sentences instead of three.
	nd := reparsed("a", old.Text, old.TextHash,
		[]store.Chapter{{ID: "d-a:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 10}, {ID: "d-a:c1", Idx: 1, Title: "B", Level: 1, Start: 10, End: 16}},
		[]store.Chunk{
			{ID: "d-a:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 9, Text: "One. Two."},
			{ID: "d-a:1", Idx: 1, ChapterIdx: 1, Start: 10, End: 16, Text: "Three."},
		})
	rep, err := s.Reparse(ctx, "d-a", nd, t0)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TextChanged || rep.OldChunks != 3 || rep.NewChunks != 2 {
		t.Errorf("report = %+v, want the same text and 3 sentences become 2", rep)
	}
	if rep.Position != store.PlaceMoved {
		t.Errorf("position = %q, want moved: the words are found, in a different sentence", rep.Position)
	}
	pos, err := s.Position(ctx, "d-a")
	if err != nil || pos.ChunkIdx != 0 || pos.WordIdx != 1 {
		t.Errorf("position = %+v, %v; want chunk 0 word 1, which is \"Two.\"", pos, err)
	}
	got, _ := s.Document(ctx, "d-a")
	if got.TextHash != old.TextHash || got.Title != "a" {
		t.Errorf("document = %+v, want the same text hash and the old title", got)
	}
}

func TestAPlaceWhoseWordsAreGoneFallsBackToTheStartOfItsChapter(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("file")), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePosition(ctx, "d-a", 2, 0, t0); err != nil { // "Three." in chapter B
		t.Fatal(err)
	}
	nd := reparsed("a", "Uno. Dos. Tres.", "hash-new",
		[]store.Chapter{{ID: "d-a:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 9}, {ID: "d-a:c1", Idx: 1, Title: "B", Level: 1, Start: 9, End: 15}},
		[]store.Chunk{
			{ID: "d-a:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "Uno."},
			{ID: "d-a:1", Idx: 1, ChapterIdx: 0, Start: 5, End: 9, Text: "Dos."},
			{ID: "d-a:2", Idx: 2, ChapterIdx: 1, Start: 10, End: 15, Text: "Tres."},
		})
	rep, err := s.Reparse(ctx, "d-a", nd, t0)
	if err != nil {
		t.Fatal(err)
	}
	pos, _ := s.Position(ctx, "d-a")
	if rep.Position != store.PlaceChapter || pos.ChunkIdx != 2 || pos.WordIdx != 0 || !rep.TextChanged {
		t.Errorf("report = %+v, position = %+v; want the start of chapter B, and the report saying so", rep, pos)
	}
}

func TestAFailureMidReparseLeavesTheOldDocumentWhole(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	old := withSource("a", []byte("file"))
	if _, _, err := s.AddDocument(ctx, old, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePosition(ctx, "d-a", 1, 0, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBookmark(ctx, "b1", "d-a", 2, 0, "", t0); err != nil {
		t.Fatal(err)
	}

	// The second sentence names a chapter that does not exist, which is found after the old rows are gone.
	bad := reparsed("a", "Uno. Dos.", "hash-bad",
		[]store.Chapter{{ID: "d-a:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 9}},
		[]store.Chunk{
			{ID: "d-a:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "Uno."},
			{ID: "d-a:1", Idx: 1, ChapterIdx: 7, Start: 5, End: 9, Text: "Dos."},
		})
	if _, err := s.Reparse(ctx, "d-a", bad, t0); err == nil {
		t.Fatal("a reparse that cannot be written succeeded")
	}

	got, err := s.Document(ctx, "d-a")
	if err != nil || got.Text != old.Text || got.TextHash != old.TextHash {
		t.Fatalf("document = %+v, %v; want the old one exactly", got, err)
	}
	chapters, _ := s.Chapters(ctx, "d-a")
	chunks, _ := s.Chunks(ctx, "d-a", 0)
	if len(chapters) != 2 || len(chunks) != 2 {
		t.Errorf("chapters = %d, chapter 0 sentences = %d; want the old 2 and 2", len(chapters), len(chunks))
	}
	if pos, err := s.Position(ctx, "d-a"); err != nil || pos.ChunkIdx != 1 {
		t.Errorf("position = %+v, %v; want it where it was", pos, err)
	}
	if marks, err := s.Bookmarks(ctx, "d-a"); err != nil || len(marks) != 1 {
		t.Errorf("bookmarks = %+v, %v; want the one it had", marks, err)
	}
}

func TestReparseRefusesWithoutAFileWithAJobRunningOrOntoAnotherDocumentsText(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("paste"), t0); err != nil { // a paste: no source
		t.Fatal(err)
	}
	same := reparsed("paste", "x", "hash-x", []store.Chapter{{ID: "p:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 1}},
		[]store.Chunk{{ID: "p:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 1, Text: "x"}})
	if _, err := s.Reparse(ctx, "d-paste", same, t0); !errors.Is(err, store.ErrNoSource) {
		t.Errorf("paste = %v, want ErrNoSource", err)
	}
	if _, err := s.Reparse(ctx, "d-nothing", same, t0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("stranger = %v, want ErrNotFound", err)
	}

	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("file")), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, withSource("b", []byte("file")), t0); err != nil {
		t.Fatal(err)
	}
	taken := same
	taken.ID, taken.TextHash = "d-a", "hash-b"
	if _, err := s.Reparse(ctx, "d-a", taken, t0); !errors.Is(err, store.ErrTextTaken) {
		t.Errorf("onto b's text = %v, want ErrTextTaken", err)
	}
	if _, _, err := s.EnqueueJob(ctx, "j1", "d-a", `{}`, 3, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reparse(ctx, "d-a", same, t0); !errors.Is(err, store.ErrBusy) {
		t.Errorf("with a queued job = %v, want ErrBusy", err)
	}
}

func TestTheOldTextUploadedAfterAReparseIsANewDocumentAndLosesNothing(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	old := withSource("a", []byte("the old file"))
	if _, _, err := s.AddDocument(ctx, old, t0); err != nil {
		t.Fatal(err)
	}
	nd := reparsed("a", "Uno.", "hash-new",
		[]store.Chapter{{ID: "d-a:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 4}},
		[]store.Chunk{{ID: "d-a:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "Uno."}})
	if _, err := s.Reparse(ctx, "d-a", nd, t0); err != nil {
		t.Fatal(err)
	}

	// The first text comes back: nothing has its hash any more, so it is a new document, and its id is taken.
	again := withSource("a", []byte("the old file, uploaded again"))
	again.Chapters[0].ID, again.Chunks[0].ID = "d-a:c0", "d-a:0"
	id, created, err := s.AddDocument(ctx, again, t0)
	if err != nil || !created || id == "d-a" {
		t.Fatalf("add = %q, %v, %v; want a new document under another id", id, created, err)
	}
	if got, err := s.Source(ctx, "d-a"); err != nil || string(got) != "the old file" {
		t.Errorf("the reparsed document's file = %q, %v; want it untouched", got, err)
	}
	if got, err := s.Source(ctx, id); err != nil || string(got) != "the old file, uploaded again" {
		t.Errorf("the new document's file = %q, %v", got, err)
	}
	if files := sourceFiles(t, dir); len(files) != 2 {
		t.Errorf("sources = %v, want one file each", files)
	}
	if chunks, err := s.Chunks(ctx, id, 0); err != nil || len(chunks) == 0 {
		t.Errorf("the new document's sentences = %v, %v", chunks, err)
	}
}

func TestWhatAPaidRecordingCostSurvivesAReparse(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("file")), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRendition(ctx, store.Rendition{
		ID: "r1", ChapterID: "c-a-1", SpecJSON: `{"v":1}`, AudioPath: "audio/r1.mp3", CostMicros: 120_000,
		TimingJSON: "[]", TimingKind: "word",
	}, t0); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SpentBy(ctx, []string{"d-a"}); got["d-a"] != 120_000 {
		t.Fatalf("before = %v, want the 120000 it cost", got)
	}

	// Even a reparse that changes nothing at all.
	same := doc("a")
	for i := range same.Chapters {
		same.Chapters[i].ID = "d-a:c" + string(rune('0'+i))
	}
	for i := range same.Chunks {
		same.Chunks[i].ID = "d-a:" + string(rune('0'+i))
	}
	if _, err := s.Reparse(ctx, "d-a", same, t0); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SpentBy(ctx, []string{"d-a"}); got["d-a"] != 120_000 {
		t.Errorf("after = %v, want the book to cost what it cost", got)
	}
	if got, _ := s.SpentByChapter(ctx, "d-a"); got[1] != 120_000 {
		t.Errorf("by chapter = %v, want it still on chapter 1", got)
	}
	// Another reparse that adds to the history adds to the sum, never replaces it.
	if err := s.PutRendition(ctx, store.Rendition{
		ID: "r2", ChapterID: "d-a:c1", SpecJSON: `{"v":1}`, AudioPath: "audio/r2.mp3", CostMicros: 30_000,
		TimingJSON: "[]", TimingKind: "word",
	}, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reparse(ctx, "d-a", same, t0); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SpentBy(ctx, []string{"d-a"}); got["d-a"] != 150_000 {
		t.Errorf("after two = %v, want 150000", got)
	}
}
