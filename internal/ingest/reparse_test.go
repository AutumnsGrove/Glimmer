package ingest_test

import (
	"errors"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/ingest"
)

func TestReparseReadsAKeptSourceByItsKind(t *testing.T) {
	cases := map[string]struct {
		raw  string
		want string
	}{
		"md":  {"# One\n\nSome words here.\n", "md"},
		"txt": {"Plain words, plainly.", "txt"},
		"url": {"<html><head><title>A page</title></head><body><article><p>" +
			"This is a paragraph long enough to be the article that the page is about, with words in it.</p></article></body></html>", "url"},
	}
	for kind, c := range cases {
		doc, err := ingest.Reparse(kind, []byte(c.raw))
		if err != nil || doc.Source != c.want || len(doc.Chapters) == 0 {
			t.Errorf("Reparse(%q) = %+v, %v; want a %q document", kind, doc, err, c.want)
		}
	}
	for _, kind := range []string{"paste", "", "pdf"} {
		if _, err := ingest.Reparse(kind, []byte("x")); !errors.Is(err, ingest.ErrUnsupported) {
			t.Errorf("Reparse(%q) = %v, want ErrUnsupported: there is no file to read again", kind, err)
		}
	}
	if _, err := ingest.Reparse("epub", []byte("not a zip")); err == nil {
		t.Error("Reparse of a broken epub succeeded")
	}
}
