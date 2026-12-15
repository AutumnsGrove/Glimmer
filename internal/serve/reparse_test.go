package serve

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

const bookV1 = "# One\n\nAlpha sentence one is here. Beta sentence two follows it.\n\n# Two\n\nGamma sentence three arrives. Delta sentence four ends it.\n"

// bookV2 is what a fixed parser would make of the same file: front matter dropped into a new paragraph, one
// sentence changed, one gone and one new.
const bookV2 = "# One\n\nA new opening line has been found. Alpha sentence one is here. Beta sentence two follows it.\n\n" +
	"# Two\n\nGamma sentence three arrives late. Delta sentence four ends it.\n"

func (w *world) upload(t *testing.T, name, body string) string {
	t.Helper()
	rec := w.post(t, "/api/v1/documents?name="+name, []byte(body), "application/octet-stream")
	wantStatus(t, rec, http.StatusCreated)
	return decodeBody[documentJSON](t, rec).ID
}

// replaceSource stands in for a parser that changed: the kept file is what is read again, so a different file
// there is a different parse.
func (w *world) replaceSource(t *testing.T, id, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(w.dir, store.SourcesDir, id), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (w *world) chunkWith(t *testing.T, id, sentence string) store.Chunk {
	t.Helper()
	chapters, err := w.store.Chapters(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range chapters {
		chunks, err := w.store.Chunks(t.Context(), id, c.Idx)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range chunks {
			if strings.Contains(k.Text, sentence) {
				return k
			}
		}
	}
	t.Fatalf("no sentence of %s holds %q", id, sentence)
	return store.Chunk{}
}

func TestReparseKeepsTheIdAndCarriesHerMarksToTheNewText(t *testing.T) {
	w := newWorld(t)
	id := w.upload(t, "book.md", bookV1)
	doc, _ := w.store.Document(t.Context(), id)

	beta := w.chunkWith(t, id, "Beta sentence")
	base := "/api/v1/documents/" + id
	wantStatus(t, w.do(t, http.MethodPut, base+"/progress", `{"chunk": `+itoa(beta.Idx)+`, "word": 2}`), http.StatusOK)
	wantStatus(t, w.do(t, http.MethodPost, base+"/bookmarks", `{"chunk": `+itoa(beta.Idx)+`, "word": 1}`), http.StatusCreated)
	start := strings.Index(doc.Text, "Beta sentence two follows it.")
	wantStatus(t, w.do(t, http.MethodPost, base+"/annotations",
		`{"start": `+itoa(start)+`, "end": `+itoa(start+len("Beta sentence two follows it."))+`, "color": "sky"}`), http.StatusCreated)
	// And one on the sentence the new parse will change.
	gamma := strings.Index(doc.Text, "Gamma sentence three arrives.")
	wantStatus(t, w.do(t, http.MethodPost, base+"/annotations",
		`{"start": `+itoa(gamma)+`, "end": `+itoa(gamma+len("Gamma sentence three arrives."))+`, "color": "rose"}`), http.StatusCreated)

	w.replaceSource(t, id, bookV2)

	// Without ?confirm=1 it parses and changes nothing, and says what would change.
	rec := w.do(t, http.MethodPost, base+"/reparse", "")
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "would_change") {
		t.Errorf("the preview = %s, want would_change", rec.Body.String())
	}
	if again, _ := w.store.Document(t.Context(), id); again.Text != doc.Text {
		t.Fatal("a preview changed the text")
	}

	rec = w.do(t, http.MethodPost, base+"/reparse?confirm=1", "")
	wantStatus(t, rec, http.StatusOK)
	got := decodeBody[map[string]any](t, rec)
	if marks, _ := got["annotations"].(map[string]any); got["text_changed"] != true || got["position"] != "moved" ||
		marks["stale"] != float64(1) || marks["moved"] != float64(1) {
		t.Errorf("answer = %v, want the text changed and her place moved", got)
	}

	now, err := w.store.Document(t.Context(), id)
	if err != nil {
		t.Fatalf("the same id must still be there: %v", err)
	}
	if now.Text == doc.Text || now.Title != doc.Title || !now.CreatedAt.Equal(doc.CreatedAt) || now.SourceKind != "md" ||
		now.SourceRef != doc.SourceRef || now.TextHash == doc.TextHash {
		t.Errorf("document = %+v, want the new text under the old id, title, kind, date and source", now)
	}
	assertSpans(t, w.store, id, now.Text)

	// Her place is on the same words in the new text, not on the same offset.
	pos, err := w.store.Position(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	newBeta := w.chunkWith(t, id, "Beta sentence")
	if pos.ChunkIdx != newBeta.Idx || pos.WordIdx != 2 {
		t.Errorf("position = chunk %d word %d, want chunk %d word 2", pos.ChunkIdx, pos.WordIdx, newBeta.Idx)
	}
	marks, err := w.store.Bookmarks(t.Context(), id)
	if err != nil || len(marks) != 1 || marks[0].ChunkIdx != newBeta.Idx || marks[0].WordIdx != 1 {
		t.Errorf("bookmarks = %+v, %v; want the one on the same sentence and word", marks, err)
	}

	list := decodeBody[struct {
		Annotations []annotationJSON `json:"annotations"`
	}](t, w.do(t, http.MethodGet, base+"/annotations", ""))
	if len(list.Annotations) != 2 {
		t.Fatalf("annotations = %+v, want both kept", list.Annotations)
	}
	for _, a := range list.Annotations {
		switch a.Color {
		case "sky":
			if a.Stale || a.Quote != "Beta sentence two follows it." || now.Text[a.Start:a.End] != a.Quote {
				t.Errorf("the moved highlight = %+v, want it on the same words, not stale", a)
			}
		case "rose":
			// "arrives." became "arrives late.", so these words are gone: the highlight stays, and says so.
			if !a.Stale {
				t.Errorf("the highlight on the changed sentence = %+v, want it kept and called stale", a)
			}
		}
	}
}

func TestReparseSpendsNothingOnASentenceThatStillExists(t *testing.T) {
	w := newWorld(t)
	id := w.upload(t, "book.md", bookV1)
	w.narrateAndWait(t, id, `{}`)
	w.box.mu.Lock()
	first := len(w.box.spoken)
	w.box.mu.Unlock()
	if first == 0 {
		t.Fatal("the first narration spoke nothing")
	}

	w.replaceSource(t, id, bookV2)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/reparse?confirm=1", ""), http.StatusOK)
	w.narrateAndWait(t, id, `{}`)

	w.box.mu.Lock()
	spoken := append([]string(nil), w.box.spoken[first:]...)
	w.box.mu.Unlock()
	// Only what is new is paid for: the added opening line and the changed sentence, nothing that was there.
	for _, s := range spoken {
		if strings.Contains(s, "Alpha sentence") || strings.Contains(s, "Beta sentence") || strings.Contains(s, "Delta sentence") {
			t.Errorf("a sentence that still exists was recorded again: %q", s)
		}
	}
	if len(spoken) == 0 {
		t.Error("nothing new was recorded, but the text has new sentences")
	}
}

func TestReparseOfADocumentWithNoSavedFileIsRefusedPlainly(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, "A pasted sentence, which has no file behind it.")["id"].(string)

	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/reparse?confirm=1", "")
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "upload the file again") {
		t.Errorf("answer = %s, want the sentence that says what to do", rec.Body.String())
	}
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/0123456789abcdef/reparse?confirm=1", ""), http.StatusNotFound)
}

func TestReparseWhenTheNewParseHasNoTextLeavesTheDocumentAlone(t *testing.T) {
	w := newWorld(t)
	id := w.upload(t, "book.md", bookV1)
	before, _ := w.store.Document(t.Context(), id)
	w.replaceSource(t, id, "# \n\n   \n")

	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/reparse?confirm=1", ""), http.StatusBadRequest)
	if after, err := w.store.Document(t.Context(), id); err != nil || after.Text != before.Text {
		t.Errorf("document after a refused reparse = %+v, %v; want it untouched", after, err)
	}
}

func TestReparseRefusesWhileTheDocumentIsBeingRecorded(t *testing.T) {
	w := newWorldWith(t, false)
	id := w.upload(t, "book.md", bookV1)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", `{}`), http.StatusAccepted)
	w.replaceSource(t, id, bookV2)

	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/reparse?confirm=1", "")
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "being recorded") {
		t.Errorf("answer = %s", rec.Body.String())
	}
}

func TestReparseRefusesToBecomeAnotherDocument(t *testing.T) {
	w := newWorld(t)
	id := w.upload(t, "book.md", bookV1)
	w.upload(t, "other.md", bookV2)
	w.replaceSource(t, id, bookV2)

	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/reparse?confirm=1", "")
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "already has exactly that text") {
		t.Errorf("answer = %s", rec.Body.String())
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// assertSpans is the TestCorpus property: every chapter and every sentence slices back out of the one text.
func assertSpans(t *testing.T, s *store.Store, id, text string) {
	t.Helper()
	chapters, err := s.Chapters(t.Context(), id)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	prev := 0
	for _, c := range chapters {
		if c.Start < prev || c.End < c.Start || c.End > len(text) {
			t.Errorf("chapter %d spans %d..%d of %d, after %d", c.Idx, c.Start, c.End, len(text), prev)
		}
		prev = c.End
		chunks, err := s.Chunks(t.Context(), id, c.Idx)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range chunks {
			if k.Start < c.Start || k.End > c.End || text[k.Start:k.End] != k.Text {
				t.Errorf("chunk %d does not slice back out of its chapter: %q vs %q", k.Idx, text[k.Start:k.End], k.Text)
			}
		}
	}
}
