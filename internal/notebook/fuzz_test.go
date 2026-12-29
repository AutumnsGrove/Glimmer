package notebook

import (
	"strings"
	"testing"
	"time"
)

// Notes' promises over arbitrary text: every path is inside Literature/Glimmer/, unique, and .md; the
// file is frontmatter (one key per line, no raw line breaks inside a value) followed by a balanced managed
// section; and the same input always renders the same bytes.
func FuzzNotesInvariants(f *testing.F) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.Add("The Hobbit", "One. Two.", "line1\nline2", "her note", "sky", "a1", "0123456789abcdef", "First")
	f.Add("", "", "", "", "", "", "id", "")
	f.Add("Café — \"quotes\"", "- list", "# heading", "note\n\nparagraph", "amber", "id-2", "id-2", "Chapter")
	f.Add("' single", "> quote", "1. numbered", "tab\there", "rose", "x", strings.Repeat("z", 90), "Long")
	f.Fuzz(func(t *testing.T, title, text, quote, note, color, anID, docID, chapter string) {
		doc := Document{
			ID: docID, Title: title, Author: title, SourceKind: "epub", SourceRef: quote,
			Text: text, CreatedAt: base,
			Chapters: []Chapter{{Idx: 0, Title: chapter, Start: 0, End: len(text)}},
			Annotations: []Annotation{
				{ID: anID, Start: 0, End: len(quote), Quote: quote, Note: note, Color: color, CreatedAt: base, UpdatedAt: base},
			},
		}
		notes := Notes([]Document{doc})
		if len(notes) != 1 {
			t.Fatalf("notes = %d", len(notes))
		}
		n := notes[0]
		if !strings.HasPrefix(n.Path, Folder+"/") || !strings.HasSuffix(n.Path, ".md") {
			t.Fatalf("path = %q", n.Path)
		}
		if strings.Count(n.Path, "/") != 2 || strings.Contains(n.Path, "..") {
			t.Fatalf("path escapes the folder: %q", n.Path)
		}
		got := string(n.Bytes)
		if !strings.HasPrefix(got, "---\n") {
			t.Fatalf("note does not start with frontmatter: %q", got)
		}
		rest := got[len("---\n"):]
		end := strings.Index(rest, "\n---\n")
		if end < 0 {
			t.Fatalf("frontmatter is not closed: %q", got)
		}
		for _, line := range strings.Split(rest[:end], "\n") {
			key, _, ok := strings.Cut(line, ": ")
			if !ok || !safeLineKey(key) {
				t.Fatalf("frontmatter line %q is not key: value", line)
			}
		}
		body := rest[end+len("\n---\n"):]
		if strings.Count(body, "<!-- app:glimmer section=highlights -->") != 1 || strings.Count(body, "<!-- /app -->") != 1 {
			t.Fatalf("section markers are not balanced: %q", body)
		}
		if again := Notes([]Document{doc}); string(again[0].Bytes) != got {
			t.Fatalf("Notes is not deterministic")
		}
	})
}

func safeLineKey(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		lower := c >= 'a' && c <= 'z'
		digit := c >= '0' && c <= '9'
		if !lower && !digit && c != '_' {
			return false
		}
	}
	return true
}
