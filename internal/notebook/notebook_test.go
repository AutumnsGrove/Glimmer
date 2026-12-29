package notebook

import (
	"strings"
	"testing"
	"time"
)

func at(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 18, 0, 0, 0, time.UTC)
}

func sampleDoc() Document {
	t1 := at(2026, 11, 19)
	t2 := at(2026, 11, 20)
	return Document{
		ID:         "0123456789abcdef",
		Title:      "The Hobbit",
		Author:     "J. R. R. Tolkien",
		SourceKind: "epub",
		SourceRef:  "https://example.test/hobbit.epub",
		Text:       "One. Two.\n\n- a hyphen line.\n\nThree. Four.",
		CreatedAt:  at(2026, 11, 18),
		Chapters: []Chapter{
			{Idx: 0, Title: "First", Start: 0, End: 9},
			{Idx: 1, Title: "Second", Start: 11, End: 27},
		},
		Annotations: []Annotation{
			{ID: "a1", Start: 0, End: 9, Quote: "One. Two.", Note: "A note with a blank line.\n\nSecond paragraph.", Color: "sky", CreatedAt: t1, UpdatedAt: t2},
			{ID: "a2", Start: 11, End: 27, Quote: "- a hyphen line.", Color: "rose", CreatedAt: t1, UpdatedAt: t1},
			{ID: "a3", Start: 29, End: 35, Quote: "Old wr", Color: "green", CreatedAt: t1, UpdatedAt: t1},
		},
	}
}

// The golden note is the shared export shape (ink docs/EXPORT.md, ink D121): frontmatter in the fixed key
// order with the app's own key last, then one managed section holding the highlights.
func TestNotesGolden(t *testing.T) {
	notes := Notes([]Document{sampleDoc()})
	if len(notes) != 1 {
		t.Fatalf("notes = %d, want 1", len(notes))
	}
	n := notes[0]
	if n.Path != "Literature/Glimmer/the-hobbit.md" {
		t.Errorf("path = %q", n.Path)
	}
	want := `---
title: "The Hobbit"
aliases: []
created: "2026-11-18T18:00:00Z"
updated: "2026-11-20T18:00:00Z"
tags: []
source_app: "glimmer"
source_id: "0123456789abcdef"
source_url: "https://example.test/hobbit.epub"
kind: "epub"
deleted: false
export_version: 1
glimmer_author: "J. R. R. Tolkien"
---
<!-- app:glimmer section=highlights -->
### First

> One. Two.
<!-- hl id=a1 color=sky -->

A note with a blank line.

Second paragraph.

### Second

> \- a hyphen line.
<!-- hl id=a2 color=rose -->

> Old wr
<!-- hl id=a3 color=green stale=true -->

<!-- /app -->
`
	if got := string(n.Bytes); got != want {
		t.Errorf("note bytes differ.\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	// the payload the ingest door receives is the same item: the body is the managed section and the
	// metadata carries every frontmatter key except the title
	if n.Title != "The Hobbit" {
		t.Errorf("payload title = %q", n.Title)
	}
	if !strings.HasPrefix(n.Body, "<!-- app:glimmer section=highlights -->\n") || !strings.HasSuffix(n.Body, "<!-- /app -->\n") {
		t.Errorf("payload body is not the one marked section:\n%s", n.Body)
	}
	if n.Metadata["source_app"] != App || n.Metadata["source_id"] != "0123456789abcdef" || n.Metadata["export_version"] != 1 {
		t.Errorf("metadata = %+v", n.Metadata)
	}
	if n.Metadata["glimmer_author"] != "J. R. R. Tolkien" || n.Metadata["source_url"] != "https://example.test/hobbit.epub" {
		t.Errorf("metadata extras = %+v", n.Metadata)
	}
	if _, ok := n.Metadata["title"]; ok {
		t.Errorf("metadata carries title; the payload's title field is the title")
	}
}

func TestNotesDocumentWithoutAnnotationsHasNoSection(t *testing.T) {
	doc := sampleDoc()
	doc.Annotations = nil
	doc.SourceRef = "/data/sources/0123456789abcdef.txt"
	doc.Author = ""
	n := Notes([]Document{doc})[0]
	if strings.Contains(string(n.Bytes), "section=highlights") || n.Body != "" {
		t.Errorf("unannotated document has a section:\n%s", n.Body)
	}
	if strings.Contains(string(n.Bytes), "source_url") {
		t.Errorf("a file reference was written as source_url:\n%s", n.Bytes)
	}
	if strings.Contains(string(n.Bytes), "glimmer_author") {
		t.Errorf("an empty author was written:\n%s", n.Bytes)
	}
}

func TestNotesTitleFallbacksAndSlug(t *testing.T) {
	docs := []Document{
		{ID: "a", Title: "  ", CreatedAt: at(2026, 1, 1)},
		{ID: "b", Title: "Café: A Year!!", CreatedAt: at(2026, 1, 2)},
		{ID: "c", Title: strings.Repeat("Long ", 40), CreatedAt: at(2026, 1, 3)},
	}
	notes := Notes(docs)
	if notes[0].Title != "Untitled" || notes[0].Path != "Literature/Glimmer/untitled.md" {
		t.Errorf("blank title = %q %q", notes[0].Title, notes[0].Path)
	}
	if notes[1].Path != "Literature/Glimmer/caf-a-year.md" {
		t.Errorf("slug = %q", notes[1].Path)
	}
	// the long title's stem is capped at 80 characters with no dangling dash
	stem := strings.TrimSuffix(strings.TrimPrefix(notes[2].Path, "Literature/Glimmer/"), ".md")
	if len(stem) > MaxSlug || strings.HasSuffix(stem, "-") {
		t.Errorf("long slug = %q (%d chars)", stem, len(stem))
	}
}

func TestNotesCollisionsAppendTheShortID(t *testing.T) {
	docs := []Document{
		{ID: "aaaa1111bbbb2222", Title: "Same Title", CreatedAt: at(2026, 1, 1)},
		{ID: "cccc3333dddd4444", Title: "same title", CreatedAt: at(2026, 1, 2)},
		{ID: "eeee5555ffff6666", Title: "SAME TITLE", CreatedAt: at(2026, 1, 3)},
	}
	notes := Notes(docs)
	paths := map[string]bool{}
	for _, n := range notes {
		if paths[strings.ToLower(n.Path)] {
			t.Errorf("duplicate path %q", n.Path)
		}
		paths[strings.ToLower(n.Path)] = true
	}
	if notes[0].Path != "Literature/Glimmer/same-title.md" {
		t.Errorf("first path = %q", notes[0].Path)
	}
	if notes[1].Path != "Literature/Glimmer/same-title-cccc3333.md" {
		t.Errorf("second path = %q", notes[1].Path)
	}
	if notes[2].Path != "Literature/Glimmer/same-title-eeee5555.md" {
		t.Errorf("third path = %q", notes[2].Path)
	}
}

// The export is deterministic: the same library in any order gives identical notes, whatever the order of
// the store's pages.
func TestNotesAreDeterministicRegardlessOfInputOrder(t *testing.T) {
	a := sampleDoc()
	b := sampleDoc()
	b.ID = "ffff0000aaaa1111"
	b.Title = "Another Book"
	b.CreatedAt = at(2026, 10, 1)

	forward := Notes([]Document{a, b})
	backward := Notes([]Document{b, a})
	if len(forward) != len(backward) {
		t.Fatalf("lengths differ")
	}
	for i := range forward {
		if forward[i].Path != backward[i].Path || string(forward[i].Bytes) != string(backward[i].Bytes) {
			t.Errorf("order changed the export at %d", i)
		}
	}
	// sorted by created time, so the older book comes first
	if forward[0].Metadata["source_id"] != b.ID {
		t.Errorf("first note = %v, want the older document", forward[0].Metadata["source_id"])
	}
}

func TestNotesAnnotationsOutsideChaptersAreStillExported(t *testing.T) {
	doc := Document{
		ID: "d", Title: "Break", Text: "One. Two.\n\nThree. Four.", CreatedAt: at(2026, 1, 1),
		Chapters: []Chapter{{Idx: 0, Title: "First", Start: 11, End: 24}},
		Annotations: []Annotation{
			{ID: "before", Start: 0, End: 4, Quote: "One.", Color: "sky"},
			{ID: "inside", Start: 11, End: 17, Quote: "Three.", Color: "amber"},
			{ID: "past", Start: 24, End: 29, Quote: "gone", Color: "rose"},
		},
	}
	body := Notes([]Document{doc})[0].Body
	for _, want := range []string{"hl id=before", "hl id=inside", "hl id=past"} {
		if !strings.Contains(body, want) {
			t.Errorf("export dropped %q:\n%s", want, body)
		}
	}
	// the mark before the first chapter is unplaced and comes before the heading; a mark past the last
	// chapter belongs to the last chapter that began before it, so it is never dropped either
	if strings.Index(body, "hl id=before") > strings.Index(body, "### First") {
		t.Errorf("unplaced mark landed after the chapter:\n%s", body)
	}
	if !strings.Contains(body, "### First\n\n> Three.\n<!-- hl id=inside color=amber -->") {
		t.Errorf("placed mark is not under its chapter:\n%s", body)
	}
	if !strings.Contains(body, "> gone\n<!-- hl id=past color=rose stale=true -->") {
		t.Errorf("mark past the last chapter was dropped:\n%s", body)
	}
	// no chapters at all: every mark is unplaced and still exported
	doc.Chapters = nil
	noChapters := Notes([]Document{doc})[0].Body
	if strings.Contains(noChapters, "### ") || !strings.Contains(noChapters, "hl id=inside") {
		t.Errorf("a document without chapters mishandled its marks:\n%s", noChapters)
	}
	// a chapter without a title is named by its position
	if got := chapterHeading(Chapter{Idx: 2}); got != "Chapter 3" {
		t.Errorf("unnamed chapter = %q", got)
	}
}

func TestNotesQuotesAndNotesAreEscaped(t *testing.T) {
	doc := Document{
		ID: "q", Title: "Quotes & \"things\"", Text: "line1\nline2\n#1 item", CreatedAt: at(2026, 1, 1),
		Chapters: []Chapter{{Idx: 0, Start: 0, End: 14}},
		Annotations: []Annotation{
			{ID: "q1", Start: 0, End: 11, Quote: "line1\nline2", Note: "Her note with *stars* and a line.", Color: ""},
		},
	}
	n := Notes([]Document{doc})[0]
	got := string(n.Bytes)
	for _, want := range []string{
		`title: "Quotes & \"things\""`,
		"> line1\n> line2\n<!-- hl id=q1 color=amber -->\n",
		"Her note with *stars* and a line.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("note is missing %q:\n%s", want, got)
		}
	}
}

func TestQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain", `"plain"`},
		{"a\"b", `"a\"b"`},
		{"back\\slash", `"back\\slash"`},
		{"line\nbreak", `"line\nbreak"`},
		{"tab\there", `"tab\there"`},
		{"bell\x07", `"bell\u0007"`},
		{"separator\u2028here", `"separator\u2028here"`},
		{"café", `"café"`},
	}
	for _, tc := range tests {
		if got := quote(tc.in); got != tc.want {
			t.Errorf("quote(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
