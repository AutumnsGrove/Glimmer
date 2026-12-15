package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

func annotation(id string, start, end int, quote, color string) store.Annotation {
	return store.Annotation{
		ID: id, DocID: "d-a", Start: start, End: end, Quote: quote, Note: "", Color: color,
	}
}

func TestAnnotationsRoundTripInTextOrderAndCascadeWithTheirDocument(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}

	// Made out of order, overlapping on purpose: overlap is allowed.
	for _, a := range []store.Annotation{
		annotation("a3", 8, 13, "Three", "green"),
		annotation("a1", 0, 4, "One.", "sky"),
		annotation("a2", 2, 9, "ne. Tw", "rose"),
	} {
		if _, err := s.AddAnnotation(ctx, a, t0, 5000); err != nil {
			t.Fatalf("add %s: %v", a.ID, err)
		}
	}

	list, err := s.Annotations(ctx, "d-a")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, a := range list {
		ids = append(ids, a.ID)
	}
	if len(ids) != 3 || ids[0] != "a1" || ids[1] != "a2" || ids[2] != "a3" {
		t.Errorf("annotation order = %v, want a1, a2, a3 by start", ids)
	}

	// A patch moves the note and color and never the offsets.
	got, err := s.UpdateAnnotation(ctx, "a2", "violet", "a note", t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got.Color != "violet" || got.Note != "a note" || got.Start != 2 || got.End != 9 {
		t.Errorf("patched = %+v, want violet, the note, the same range", got)
	}
	if _, err := s.UpdateAnnotation(ctx, "nope", "sky", "", t0); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("patching a missing annotation gave %v, want ErrNotFound", err)
	}

	if err := s.DeleteDocument(ctx, "d-a"); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Annotations(ctx, "d-a"); err != nil || len(list) != 0 {
		t.Errorf("annotations after deleting the document = %v, %v; want none", list, err)
	}
	if err := s.DeleteAnnotation(ctx, "a1"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting twice gave %v, want ErrNotFound", err)
	}
}

func TestAnnotationsStopAtTheDocumentCap(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddAnnotation(ctx, annotation("ok", 0, 4, "One.", "sky"), t0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddAnnotation(ctx, annotation("over", 5, 9, "Two.", "rose"), t0, 1); !errors.Is(err, store.ErrTooMany) {
		t.Errorf("a second annotation at a cap of one gave %v, want ErrTooMany", err)
	}
}

func TestAnnotationReadsBackOne(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, doc("a"), t0); err != nil {
		t.Fatal(err)
	}
	made, err := s.AddAnnotation(ctx, annotation("a1", 0, 4, "One.", "sky"), t0, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Annotation(ctx, "a1")
	if err != nil || got.ID != made.ID || got.Quote != "One." || got.Color != "sky" || !got.CreatedAt.Equal(t0) {
		t.Errorf("Annotation = %+v, %v; want the row just made", got, err)
	}
}
