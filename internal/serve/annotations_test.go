package serve

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

// saveDoc stores a document the test built, the way ingest will, so an annotation has a real text and
// chapters to point into.
func (w *world) saveDoc(t *testing.T, id, title, text string, chapters []store.Chapter) {
	t.Helper()
	if _, _, err := w.store.AddDocument(t.Context(), store.NewDocument{
		Document: store.Document{ID: id, Title: title, SourceKind: "paste", Text: text, TextHash: "hash-" + id, WordCount: len(strings.Fields(text))},
		Chapters: chapters,
	}, time.Now()); err != nil {
		t.Fatalf("save document: %v", err)
	}
}

func TestAnnotationEndpointsAndStatuses(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	base := "/api/v1/documents/" + id + "/annotations"

	// A highlight's quote is filled from the text, not sent by the client.
	rec := w.do(t, http.MethodPost, base, `{"start": 0, "end": 10, "color": "sky"}`)
	wantStatus(t, rec, http.StatusCreated)
	made := decodeBody[annotationJSON](t, rec)
	if made.Quote != "Alpha one." || made.Color != "sky" || made.Stale || made.ID == "" {
		t.Fatalf("annotation = %+v, want the sentence's own text, sky, not stale", made)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/v1/annotations/"+made.ID {
		t.Errorf("Location = %q", loc)
	}

	// A second at an earlier... no, later start, so the list order is tested too.
	rec = w.do(t, http.MethodPost, base, `{"start": 15, "end": 24, "color": "rose", "note": "keep"}`)
	wantStatus(t, rec, http.StatusCreated)
	second := decodeBody[annotationJSON](t, rec)
	if second.Note != "keep" {
		t.Errorf("note = %q, want keep", second.Note)
	}

	list := decodeBody[struct {
		Annotations []annotationJSON `json:"annotations"`
	}](t, w.do(t, http.MethodGet, base, ""))
	if len(list.Annotations) != 2 || list.Annotations[0].ID != made.ID {
		t.Fatalf("annotations = %+v, want the two in start order", list.Annotations)
	}

	// PATCH moves the color and note, never the offsets.
	rec = w.do(t, http.MethodPatch, "/api/v1/annotations/"+made.ID, `{"color": "violet", "note": "a note"}`)
	wantStatus(t, rec, http.StatusOK)
	patched := decodeBody[annotationJSON](t, rec)
	if patched.Color != "violet" || patched.Note != "a note" || patched.Start != 0 || patched.End != 10 {
		t.Errorf("patched = %+v, want violet, the note, the same range", patched)
	}

	// A range that is empty, backwards, past the text, inside a character, or too long is refused.
	for _, body := range []string{
		`{}`,
		`{"start": 0, "end": 0, "color": "sky"}`,
		`{"start": 9, "end": 4, "color": "sky"}`,
		`{"start": 0, "end": 9999, "color": "sky"}`,
		`{"start": 0, "end": 10, "color": "teal"}`,
		`{"start": 0, "end": 10, "color": "sky", "note": "` + strings.Repeat("x", maxAnnotationBytes+1) + `"}`,
	} {
		wantStatus(t, w.do(t, http.MethodPost, base, body), http.StatusBadRequest)
	}

	// An offset inside a character, on a document that has one.
	multi := "fedcba9876543210"
	w.saveDoc(t, multi, "Café", "Café noir.", []store.Chapter{{ID: "mc0", Idx: 0, Start: 0, End: 10}})
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/"+multi+"/annotations",
		`{"start": 4, "end": 9, "color": "sky"}`), http.StatusBadRequest)

	// A highlight longer than the bound, on a document long enough to hold one.
	long := "aaaaaaaabbbbbbbb"
	w.saveDoc(t, long, "Long", strings.Repeat("a", maxAnnotationBytes+10),
		[]store.Chapter{{ID: "lc0", Idx: 0, Start: 0, End: maxAnnotationBytes + 10}})
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/"+long+"/annotations",
		`{"start": 0, "end": 4001, "color": "sky"}`), http.StatusBadRequest)

	// PATCH refusals and missing rows.
	for _, body := range []string{
		`{}`,
		`{"color": "teal"}`,
		`{"note": "` + strings.Repeat("x", maxAnnotationBytes+1) + `"}`,
	} {
		wantStatus(t, w.do(t, http.MethodPatch, "/api/v1/annotations/"+made.ID, body), http.StatusBadRequest)
	}
	wantStatus(t, w.do(t, http.MethodPatch, "/api/v1/annotations/"+"0123456789abcdef", `{"color": "sky"}`), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodPatch, "/api/v1/annotations/xyzzy", `{"color": "sky"}`), http.StatusNotFound)

	// Missing documents and rows.
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents/nope/annotations", ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents/nope/annotations.md", ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/nope/annotations",
		`{"start": 0, "end": 1, "color": "sky"}`), http.StatusNotFound)

	// DELETE is 204 the first time and 404 after.
	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/annotations/"+made.ID, ""), http.StatusNoContent)
	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/annotations/"+made.ID, ""), http.StatusNotFound)
}

func TestAnnotationCapAnswersConflict(t *testing.T) {
	w := newWorld(t)
	w.api.MaxAnnotations = 1
	id := w.twoChapters(t)
	base := "/api/v1/documents/" + id + "/annotations"
	wantStatus(t, w.do(t, http.MethodPost, base, `{"start": 0, "end": 10, "color": "sky"}`), http.StatusCreated)
	wantStatus(t, w.do(t, http.MethodPost, base, `{"start": 15, "end": 24, "color": "rose"}`), http.StatusConflict)
}

// A reparse can move the text under an annotation (#42). The row stays, says it is stale, and is never dropped
// or hidden.
func TestAStaleAnnotationIsReturnedAndExported(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	if _, err := w.store.AddAnnotation(t.Context(), store.Annotation{
		ID: "aaaabbbbccccdddd", DocID: id, Start: 0, End: 10, Quote: "the old words", Color: "sky",
	}, time.Now(), 5000); err != nil {
		t.Fatal(err)
	}

	list := decodeBody[struct {
		Annotations []annotationJSON `json:"annotations"`
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/annotations", ""))
	if len(list.Annotations) != 1 || !list.Annotations[0].Stale {
		t.Fatalf("annotations = %+v, want the mismatched row, marked stale", list.Annotations)
	}
	if list.Annotations[0].Quote != "the old words" {
		t.Errorf("quote = %q, want the stored words", list.Annotations[0].Quote)
	}

	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/annotations.md", "")
	wantStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), "(the text has changed)") {
		t.Errorf("export lost the stale note:\n%s", rec.Body.String())
	}
}

func TestAnnotationsExportGolden(t *testing.T) {
	w := newWorld(t)
	body := "One. Two.\n\n- a hyphen line.\n\nThree. Four."
	id := "0123456789abcdef"
	// Chapter spans are the real ones: adjacent, with the paragraph break between them belonging to neither,
	// which is what text.Assemble writes.
	w.saveDoc(t, id, "Export", body, []store.Chapter{
		{ID: "c0", Idx: 0, Title: "First", Level: 1, Start: 0, End: 9},
		{ID: "c1", Idx: 1, Title: "Second", Level: 1, Start: 11, End: len(body)},
	})

	for _, a := range []store.Annotation{
		{ID: "a0000000000001", DocID: id, Start: 0, End: 9, Quote: "One. Two.", Note: "A note with a blank line.\n\nSecond paragraph.", Color: "sky"},
		{ID: "a0000000000002", DocID: id, Start: 11, End: 27, Quote: "- a hyphen line.", Color: "rose"},
		{ID: "a0000000000003", DocID: id, Start: 29, End: 35, Quote: "Old wr", Color: "green"},
	} {
		if _, err := w.store.AddAnnotation(t.Context(), a, time.Now(), 5000); err != nil {
			t.Fatal(err)
		}
	}

	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/annotations.md", "")
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	want, err := os.ReadFile("testdata/annotations.golden.md")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got := rec.Body.String(); got != string(want) {
		t.Errorf("export differs from the golden.\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// The paragraph break between two chapters is inside neither span, and a moved offset can land past the last
// chapter. Both must still be exported: an annotation is never silently dropped (D38).
func TestAnnotationsOutsideAChapterSpanAreStillExported(t *testing.T) {
	w := newWorld(t)
	body := "One. Two.\n\nThree."
	id := "1111111111111111"
	w.saveDoc(t, id, "Break", body, []store.Chapter{
		{ID: "bc0", Idx: 0, Title: "First", Level: 1, Start: 0, End: 9},
		{ID: "bc1", Idx: 1, Title: "Second", Level: 1, Start: 11, End: len(body)},
	})
	for _, a := range []store.Annotation{
		{ID: "break0000000000", DocID: id, Start: 9, End: 11, Quote: "\n\n", Color: "sky"},
		{ID: "past00000000000", DocID: id, Start: len(body), End: len(body) + 4, Quote: "gone", Color: "rose"},
	} {
		if _, err := w.store.AddAnnotation(t.Context(), a, time.Now(), 5000); err != nil {
			t.Fatal(err)
		}
	}

	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/annotations.md", "")
	wantStatus(t, rec, http.StatusOK)
	got := rec.Body.String()
	for _, id := range []string{"glimmer: break0000000000", "glimmer: past00000000000"} {
		if !strings.Contains(got, id) {
			t.Errorf("export dropped %q:\n%s", id, got)
		}
	}
}
