package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

// searchDoc is a one-chapter document whose sentences are the given texts, laid out in one string.
func searchDoc(name string, sentences ...string) store.NewDocument {
	var text string
	nd := store.NewDocument{Document: store.Document{ID: "d-" + name, Title: name, SourceKind: "paste", TextHash: "hash-" + name}}
	for i, s := range sentences {
		if i > 0 {
			text += " "
		}
		nd.Chunks = append(nd.Chunks, store.Chunk{
			ID: "k-" + name + "-" + string(rune('0'+i)), Idx: i, ChapterIdx: 0, Start: len(text), End: len(text) + len(s), Text: s,
		})
		text += s
	}
	nd.Text, nd.WordCount = text, len(text)
	nd.Chapters = []store.Chapter{{ID: "c-" + name, Idx: 0, Title: "One", Level: 1, Start: 0, End: len(text)}}
	return nd
}

func find(t *testing.T, s *store.Store, doc, query string) []store.Hit {
	t.Helper()
	hits, _, err := s.Search(t.Context(), doc, query, 50)
	if err != nil {
		t.Fatalf("Search(%q): %v", query, err)
	}
	return hits
}

func idxs(hits []store.Hit) []int {
	out := make([]int, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.ChunkIdx)
	}
	return out
}

// The one test that fails if the build this binary is made from has no FTS5: the migration would not have
// applied at all, and this is the sentence that says why (#70, `CGO_ENABLED=0` and modernc.org/sqlite).
func TestSearchFindsASentenceByItsWords(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, searchDoc("a",
		"Call me Ishmael.", "Some years ago, never mind how long precisely.", "Whenever I find myself growing grim, Ishmael said."), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, searchDoc("b", "Ishmael is in the other book too."), t0); err != nil {
		t.Fatal(err)
	}

	if got := idxs(find(t, s, "d-a", "ishmael")); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("ishmael = %v, want sentences 0 and 2 of this book only, in order", got)
	}
	hits := find(t, s, "d-a", "never mind")
	if len(hits) != 1 || hits[0].ChunkIdx != 1 || hits[0].ChapterIdx != 0 || hits[0].Text != "Some years ago, never mind how long precisely." {
		t.Errorf("never mind = %+v, want the second sentence with its chapter and text", hits)
	}
	if h := hits[0]; h.End-h.Start != len(h.Text) {
		t.Errorf("hit span %d..%d is not the sentence's length %d", h.Start, h.End, len(h.Text))
	}
	if got := idxs(find(t, s, "d-a", "grow")); len(got) != 1 || got[0] != 2 {
		t.Errorf("grow = %v, want a prefix match on growing", got)
	}
	if got := find(t, s, "d-a", "whale"); len(got) != 0 {
		t.Errorf("whale = %v, want nothing", got)
	}
}

func TestSearchFoldsCaseAndAccents(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, searchDoc("a", "We sat in the café.", "The Résumé was long."), t0); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{"CAFE": 0, "café": 0, "resume": 1} {
		if got := idxs(find(t, s, "d-a", q)); len(got) != 1 || got[0] != want {
			t.Errorf("%q = %v, want sentence %d", q, got, want)
		}
	}
}

func TestSearchTakesWhatIsTypedAsWordsNeverAsSyntax(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, searchDoc("a", "A well-known fix, not a hack.", `He said "no" twice.`), t0); err != nil {
		t.Fatal(err)
	}
	// None of these may be an error, whatever FTS5 would make of them bare.
	for _, q := range []string{`NOT`, `well-known`, `"unbalanced`, `a OR`, `(`, `*`, `col:text`, `NEAR(a b)`, `"`, `-`, `fix AND`} {
		if _, _, err := s.Search(ctx, "d-a", q, 10); err != nil {
			t.Errorf("Search(%q) failed: %v", q, err)
		}
	}
	if got := idxs(find(t, s, "d-a", "well-known")); len(got) != 1 || got[0] != 0 {
		t.Errorf("well-known = %v, want sentence 0", got)
	}
	if got := idxs(find(t, s, "d-a", `"not a hack"`)); len(got) != 1 || got[0] != 0 {
		t.Errorf("a quoted phrase = %v, want sentence 0", got)
	}
	if got := find(t, s, "d-a", "   "); len(got) != 0 {
		t.Errorf("blank = %v, want nothing", got)
	}
}

func TestSearchLimitsAndSaysThereIsMore(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, searchDoc("a", "one tide.", "two tide.", "three tide."), t0); err != nil {
		t.Fatal(err)
	}
	hits, more, err := s.Search(ctx, "d-a", "tide", 2)
	if err != nil || len(hits) != 2 || !more {
		t.Errorf("limit 2 = %d hits, more %v, %v; want 2 and more", len(hits), more, err)
	}
	if hits, more, _ := s.Search(ctx, "d-a", "tide", 3); len(hits) != 3 || more {
		t.Errorf("limit 3 = %d hits, more %v; want all 3 and no more", len(hits), more)
	}
}

// The index is derived from the sentences by triggers, so replacing a document's sentences replaces what can be
// found, in the same transaction, and nothing can find text that is gone (#70, D48).
func TestSearchFollowsAReparseAndADelete(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	old := withSource("a", []byte("file")) // "One. Two. Three."
	if _, _, err := s.AddDocument(ctx, old, t0); err != nil {
		t.Fatal(err)
	}
	if len(find(t, s, "d-a", "three")) != 1 {
		t.Fatal("the old text is not searchable before the reparse")
	}
	nd := reparsed("a", "Uno. Dos.", "hash-new",
		[]store.Chapter{{ID: "d-a:c0", Idx: 0, Title: "A", Level: 1, Start: 0, End: 9}},
		[]store.Chunk{
			{ID: "d-a:0", Idx: 0, ChapterIdx: 0, Start: 0, End: 4, Text: "Uno."},
			{ID: "d-a:1", Idx: 1, ChapterIdx: 0, Start: 5, End: 9, Text: "Dos."},
		})
	if _, err := s.Reparse(ctx, "d-a", nd, t0); err != nil {
		t.Fatal(err)
	}
	if got := find(t, s, "d-a", "three"); len(got) != 0 {
		t.Errorf("the old text is still found after a reparse: %+v", got)
	}
	if got := find(t, s, "d-a", "dos"); len(got) != 1 || got[0].ChunkIdx != 1 || got[0].Start != 5 {
		t.Errorf("the new text = %+v, want sentence 1 at its new offset", got)
	}

	if err := s.DeleteDocument(ctx, "d-a"); err != nil {
		t.Fatal(err)
	}
	if got := find(t, s, "d-a", "dos"); len(got) != 0 {
		t.Errorf("a deleted document is still found: %+v", got)
	}
}

func TestMatchExpr(t *testing.T) {
	for q, want := range map[string]string{
		"":                  "",
		"  ":                "",
		"whale":             `"whale"*`,
		"white whale":       `"white" "whale"*`,
		`"white whale"`:     `"white whale"`,
		`"white whale" sea`: `"white whale" "sea"*`,
		`sea "white whale"`: `"sea" "white whale"`,
		`say "hi`:           `"say" "hi"`,
		`a "quote`:          `"a" "quote"`,
		"well-known":        `"well-known"*`,
		"---":               "",
	} {
		if got, err := store.MatchExpr(q); err != nil || got != want {
			t.Errorf("MatchExpr(%q) = %s, %v, want %s", q, got, err, want)
		}
	}
}

// A query over the term limit is refused, not shortened: a shortened one would return sentences that lack a word
// the reader typed, and would mark an earlier word as the one still being typed.
func TestSearchRefusesTooManyTermsInsteadOfDroppingSome(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, searchDoc("a", "a b c d e f g h i j k l m."), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Search(ctx, "d-a", "a b c d e f g h i j k l", 5); err != nil { // twelve
		t.Errorf("twelve terms = %v, want it answered", err)
	}
	if _, _, err := s.Search(ctx, "d-a", "a b c d e f g h i j k l m", 5); !errors.Is(err, store.ErrTooManyTerms) {
		t.Errorf("thirteen terms = %v, want ErrTooManyTerms", err)
	}
	if _, err := store.MatchExpr(strings.Repeat("w ", 13)); !errors.Is(err, store.ErrTooManyTerms) {
		t.Errorf("MatchExpr of thirteen = %v, want ErrTooManyTerms", err)
	}
}

// The word a hit opens at is the first word of the sentence that is the first thing typed, as the index sees
// it: whole for an earlier term, a prefix only for the one still being typed, and blind to accents and to which
// apostrophe the book uses.
func TestAHitOpensAtTheWordThatWasTyped(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, searchDoc("a",
		"There the cat sat.", "The cat\u2019s hat was red.", "Un caf\u00e9 au lait.",
		"The dog saw the cat.", "Well, well-known."), t0); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		q        string
		sentence int
		word     int
	}{
		{"the cat", 0, 1},   // not "There", which only shares a prefix with the whole word "the"
		{"cat's", 1, 1},     // typed with a straight apostrophe, printed with a curly one
		{"cafe", 2, 1},      // accents fold
		{"caf", 2, 1},       // the last term is a prefix
		{`"the cat"`, 0, 1}, // a phrase opens at its first word
		{`"the cat"`, 3, 3}, // the whole phrase, not the earlier "The" that only shares its first token
		{"well-known", 4, 1},
	} {
		hits := find(t, s, "d-a", c.q)
		var got *store.Hit
		for i := range hits {
			if hits[i].ChunkIdx == c.sentence {
				got = &hits[i]
			}
		}
		if got == nil || got.Word != c.word {
			t.Errorf("%q: hit in sentence %d = %+v, want word %d", c.q, c.sentence, got, c.word)
		}
	}
}
