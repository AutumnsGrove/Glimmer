package serve

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type searchAnswer struct {
	Query string    `json:"query"`
	Hits  []hitJSON `json:"hits"`
	More  bool      `json:"more"`
}

func (w *world) search(t *testing.T, id, q string, extra string) (*searchAnswer, int) {
	t.Helper()
	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/search?q="+url.QueryEscape(q)+extra, "")
	if rec.Code != http.StatusOK {
		return nil, rec.Code
	}
	got := decodeBody[searchAnswer](t, rec)
	return &got, rec.Code
}

func TestSearchAnswersWithTheAddressOfEachSentence(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t) // "Alpha one. Alpha two.\n\nBeta one. Beta two. Beta three."
	doc, _ := w.store.Document(t.Context(), id)

	got, code := w.search(t, id, "beta TWO", "")
	if code != http.StatusOK || len(got.Hits) != 1 || got.More {
		t.Fatalf("beta two = %+v, %d; want the one sentence", got, code)
	}
	h := got.Hits[0]
	if h.Text != "Beta two." || h.Chapter != 1 || h.Word != 0 || doc.Text[h.Start:h.End] != h.Text {
		t.Errorf("hit = %+v, want the sentence, its chapter, word 0, and offsets that slice back out of the text", h)
	}
	// The word is where the first typed word is, so a link built from the hit lands on it (D46).
	if got, _ := w.search(t, id, "two", ""); len(got.Hits) != 2 || got.Hits[0].Word != 1 {
		t.Errorf("two = %+v, want both sentences and the word index of \"two\"", got)
	}
	if got, _ := w.search(t, id, "alp", ""); len(got.Hits) != 2 {
		t.Errorf("alp = %+v, want the prefix to match both Alpha sentences", got)
	}
	if got, code := w.search(t, id, "", ""); code != http.StatusOK || len(got.Hits) != 0 || got.Hits == nil {
		t.Errorf("empty = %+v, %d; want an empty list, not null and not an error", got, code)
	}
	if got, _ := w.search(t, id, "one", "&limit=1"); len(got.Hits) != 1 || !got.More {
		t.Errorf("limit 1 = %+v, want one hit and more", got)
	}
}

func TestSearchRefusesWhatItCannotAnswer(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	for name, c := range map[string]struct {
		path string
		want int
	}{
		"a missing document": {"/api/v1/documents/0123456789abcdee/search?q=x", http.StatusNotFound},
		"a long query":       {"/api/v1/documents/" + id + "/search?q=" + strings.Repeat("a", 201), http.StatusBadRequest},
		"too many words":     {"/api/v1/documents/" + id + "/search?q=" + url.QueryEscape("a b c d e f g h i j k l m"), http.StatusBadRequest},
		"a bad limit":        {"/api/v1/documents/" + id + "/search?q=a&limit=0", http.StatusBadRequest},
		"a word limit":       {"/api/v1/documents/" + id + "/search?q=a&limit=many", http.StatusBadRequest},
	} {
		if rec := w.do(t, http.MethodGet, c.path, ""); rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", name, rec.Code, c.want)
		}
	}
	// Query syntax is words, never an error.
	for _, q := range []string{`"`, `NOT`, `a OR`, `(`, `*`, `col:text`} {
		if _, code := w.search(t, id, q, ""); code != http.StatusOK {
			t.Errorf("q=%q answered %d, want 200", q, code)
		}
	}
}

// The bound is in characters, not bytes: an accented query under it is not too long.
func TestSearchCountsCharactersNotBytes(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	if _, code := w.search(t, id, strings.Repeat("\u00e9", 150), ""); code != http.StatusOK { // 300 bytes, 150 characters
		t.Errorf("150 accented characters answered %d, want 200", code)
	}
	if _, code := w.search(t, id, strings.Repeat("\u00e9", 201), ""); code != http.StatusBadRequest {
		t.Errorf("201 characters answered %d, want 400", code)
	}
}
