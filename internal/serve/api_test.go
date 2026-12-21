package serve

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/chunk"
	"github.com/AutumnsGrove/glimmer/internal/fetch"
	"github.com/AutumnsGrove/glimmer/internal/ingest"
	"github.com/AutumnsGrove/glimmer/internal/narrate"
	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/voice"
)

// fakeBox is a voice.Driver that answers without a network: the "audio" is the text in brackets and each
// space-separated word takes a hundred milliseconds.
type fakeBox struct {
	mu      sync.Mutex
	spoken  []string
	asleep  bool
	voices  []string
	voiceEr error
}

func (f *fakeBox) Name() string  { return "fake-box" }
func (f *fakeBox) Model() string { return voice.ModelKokoro }
func (f *fakeBox) Capability() voice.Capability {
	return voice.Capability{Timings: "word", Granularity: voice.GranularitySentence}
}
func (f *fakeBox) Voices(context.Context) ([]string, error) { return f.voices, f.voiceEr }

func (f *fakeBox) Probe(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.asleep {
		return errors.New("connection refused")
	}
	return nil
}

func (f *fakeBox) Speak(_ context.Context, req voice.Request) (voice.Result, error) {
	f.mu.Lock()
	f.spoken = append(f.spoken, req.Text)
	f.mu.Unlock()
	var words []voice.Word
	at := 0
	for i := 0; i < len(req.Text); {
		for i < len(req.Text) && req.Text[i] == ' ' {
			i++
		}
		j := i
		for j < len(req.Text) && req.Text[j] != ' ' {
			j++
		}
		if j > i {
			words = append(words, voice.Word{Start: i, End: j, StartMS: at, EndMS: at + 100})
			at += 100
		}
		i = j
	}
	return voice.Result{
		Audio: []byte("[" + req.Text + "]"), Words: words, Engine: "fake", Model: req.Model, Voice: req.Voice,
		SampleRate: 24000, Channels: 1, BitrateKbps: 128, DurationMS: at, Source: "fake-box",
	}, nil
}

// fakePaid is a chapter-granularity driver, like the paid fallback: it records a whole chapter in one call.
type fakePaid struct {
	mu    sync.Mutex
	calls int
}

func (f *fakePaid) Name() string  { return "fake-paid" }
func (f *fakePaid) Model() string { return voice.ModelKokoro }
func (f *fakePaid) Capability() voice.Capability {
	return voice.Capability{Timings: "word", CostPerAudioHourUSD: 0.054, Granularity: voice.GranularityChapter}
}
func (f *fakePaid) Probe(context.Context) error { return nil }

func (f *fakePaid) Speak(_ context.Context, req voice.Request) (voice.Result, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	var words []voice.Word
	at := 0
	for i := 0; i < len(req.Text); {
		for i < len(req.Text) && req.Text[i] == ' ' {
			i++
		}
		j := i
		for j < len(req.Text) && req.Text[j] != ' ' {
			j++
		}
		if j > i {
			words = append(words, voice.Word{Start: i, End: j, StartMS: at, EndMS: at + 100})
			at += 100
		}
		i = j
	}
	return voice.Result{
		Audio: []byte("paid:" + req.Text), Words: words, Engine: "kokoro", Model: req.Model, Voice: req.Voice,
		SampleRate: 24000, Channels: 1, DurationMS: at, Source: f.Name(),
	}, nil
}

func (f *fakePaid) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type world struct {
	handler http.Handler
	store   *store.Store
	box     *fakeBox
	api     *API
	dir     string
}

// newWorld builds the whole stack behind the handler, with the workers running.
func newWorld(t *testing.T) *world { return newWorldWith(t, true) }

// newWorldWith builds the whole stack behind the handler. Without workers nothing narrates: that is the state a
// box is in before its workers start, and the only state in which a queued job stays queued.
func newWorldWith(t *testing.T, workers bool) *world {
	t.Helper()
	return newWorldWithExtra(t, workers)
}

// newWorldWithExtra is newWorldWith with drivers after the sentence box, such as a chapter-granularity one.
func newWorldWithExtra(t *testing.T, workers bool, extra ...voice.Driver) *world {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	db, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	box := &fakeBox{voices: []string{"af_heart", "am_adam"}}
	drivers := append([]voice.Driver{box}, extra...)
	chain := voice.NewChain(drivers, voice.Options{})
	svc := narrate.New(narrate.Config{Store: db, Speaker: chain, DataDir: dir})

	if workers {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); _ = svc.Run(ctx) }()
		t.Cleanup(func() { cancel(); <-done })
	}

	api := &API{Store: db, Narrate: svc, Voices: chain}
	return &world{handler: New(Options{Version: testStamp, Static: testBuild(), API: api}), store: db, box: box, api: api, dir: dir}
}

func (w *world) do(t *testing.T, method, path, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	var rd *strings.Reader
	if body != "" {
		rd = strings.NewReader(body)
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, rd)
	if body == "" {
		req.ContentLength = 0
	}
	req.Header.Set(identityHeader, testLogin)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

// post is do for a body that is bytes rather than a string, which is how an upload arrives.
func (w *world) post(t *testing.T, path string, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set(identityHeader, testLogin)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body is not the JSON expected: %v\n%s", err, rec.Body.String())
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d\n%s", rec.Code, want, rec.Body.String())
	}
}

const sampleText = "The curb was wet. The bus was already pulling away.\n\nShe ran anyway."

func (w *world) paste(t *testing.T, text string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"text": text})
	rec := w.do(t, http.MethodPost, "/api/v1/documents", string(body))
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("paste status = %d\n%s", rec.Code, rec.Body.String())
	}
	return decodeBody[map[string]any](t, rec)
}

// twoChapters saves a document with two chapters, which a paste cannot make until ingest lands (S2), by
// building it the way ingest will: chapter spans over one text, and sentences chunked inside each.
func (w *world) twoChapters(t *testing.T) string {
	t.Helper()
	body := "Alpha one. Alpha two.\n\nBeta one. Beta two. Beta three."
	cut := strings.Index(body, "Beta")
	nd := store.NewDocument{
		Document: store.Document{ID: "0123456789abcdef", Title: "Two parts", SourceKind: "paste", Text: body, TextHash: "twochapters", WordCount: len(strings.Fields(body))},
		Chapters: []store.Chapter{
			{ID: "c0", Idx: 0, Title: "Alpha", Level: 1, Start: 0, End: cut},
			{ID: "c1", Idx: 1, Title: "Beta", Level: 1, Start: cut, End: len(body)},
		},
	}
	n := 0
	for ci, ch := range nd.Chapters {
		for _, sp := range chunk.Split(body[ch.Start:ch.End]) {
			start, end := ch.Start+sp.Start, ch.Start+sp.End
			nd.Chunks = append(nd.Chunks, store.Chunk{ID: "k" + strings.Repeat("x", n), Idx: n, ChapterIdx: ci, Start: start, End: end, Text: body[start:end]})
			n++
		}
	}
	if _, _, err := w.store.AddDocument(t.Context(), nd, time.Now()); err != nil {
		t.Fatalf("save: %v", err)
	}
	return nd.ID
}

// narrateAndWait queues a narration with the given body and waits for its job to finish.
func (w *world) narrateAndWait(t *testing.T, id, body string) map[string]any {
	t.Helper()
	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", body)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("narrate status = %d\n%s", rec.Code, rec.Body.String())
	}
	job := decodeBody[struct {
		Job map[string]any `json:"job"`
	}](t, rec).Job
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		got := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/jobs/"+job["id"].(string), ""))
		if got["state"] == "done" || got["state"] == "failed" {
			return got
		}
	}
	t.Fatalf("job %v never finished", job["id"])
	return nil
}

func TestTheAPIIsBehindTheLogin(t *testing.T) {
	w := newWorld(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/documents", nil)
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusUnauthorized)

	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/audio/assembly/"+strings.Repeat("a", 64), nil)
	rec = httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusUnauthorized)
}

// fakePage is a fetcher that answers with a page it was given. It is how the API's link path is tested without
// a network: the shipped fetcher refuses loopback, and it should.
type fakePage struct {
	body        string
	contentType string
}

func (f fakePage) Fetch(context.Context, string) (fetch.Link, error) {
	return fetch.Link{Body: []byte(f.body), ContentType: f.contentType}, nil
}

// A link arrives through the API as a document whose text is the page's prose and whose title is the page's own.
func TestALinkBecomesADocument(t *testing.T) {
	w := newWorld(t)
	w.api.Fetch = fakePage{
		contentType: "text/html; charset=utf-8",
		body: `<html><head><meta property="og:title" content="Linked Piece"></head><body>
			<nav><a href="/">Home</a></nav>
			<article><p>The linked piece says something worth listening to, at enough length to be prose.</p></article>
			<footer><p>All rights reserved.</p></footer></body></html>`,
	}

	rec := w.do(t, http.MethodPost, "/api/v1/documents", `{"url": "https://example.com/piece"}`)
	wantStatus(t, rec, http.StatusCreated)
	doc := decodeBody[documentJSON](t, rec)
	if doc.Title != "Linked Piece" || doc.Source != "url" {
		t.Errorf("document = %q / %q, want the page's title and source url", doc.Title, doc.Source)
	}
	if !strings.Contains(doc.Text, "worth listening to") {
		t.Errorf("document text = %q, want the page's prose", doc.Text)
	}
	if strings.Contains(doc.Text, "All rights reserved") || strings.Contains(doc.Text, "Home") {
		t.Errorf("document text kept the page's furniture: %q", doc.Text)
	}
}

func TestSavingTheSameTextTwiceReturnsTheSameDocument(t *testing.T) {
	w := newWorld(t)
	body, _ := json.Marshal(map[string]string{"title": "Willows", "text": sampleText})

	first := w.do(t, http.MethodPost, "/api/v1/documents", string(body))
	wantStatus(t, first, http.StatusCreated)
	second := w.do(t, http.MethodPost, "/api/v1/documents", string(body))
	wantStatus(t, second, http.StatusOK)

	a, b := decodeBody[map[string]any](t, first), decodeBody[map[string]any](t, second)
	if a["id"] != b["id"] {
		t.Errorf("ids %v and %v: saving twice created a second document", a["id"], b["id"])
	}
	if loc := first.Header().Get("Location"); loc != "/api/v1/documents/"+a["id"].(string) {
		t.Errorf("Location = %q", loc)
	}
	if a["title"] != "Willows" || a["word_count"] != float64(13) || a["chunks"] != float64(3) || a["progress"] != nil {
		t.Errorf("document = %v", a)
	}
	if chapters := a["chapters"].([]any); len(chapters) != 1 {
		t.Errorf("%d chapters, want 1", len(chapters))
	}
	if a["text"] != sampleText {
		t.Errorf("text = %q, want the normalised text back", a["text"])
	}
}

// TestTheAppThatSentADocumentIsItsOrigin is the happy route for the field, the browser door's empty answer,
// and the refusal of a bearer token that matches nothing.
func TestTheAppThatSentADocumentIsItsOrigin(t *testing.T) {
	w := newWorld(t)
	const inkToken = "ink-test-token-not-a-secret"
	w.handler = New(Options{
		Version: testStamp, Static: testBuild(), API: w.api,
		Tokens: map[string]string{testConsumer: testToken, "ink": inkToken},
	})

	harbor := w.do(t, http.MethodPost, "/api/v1/documents",
		`{"text": "Harbor sent this sentence."}`, "Authorization", "Bearer "+testToken)
	wantStatus(t, harbor, http.StatusCreated)
	if got := decodeBody[documentJSON](t, harbor).Origin; got != "harbor" {
		t.Errorf("origin on a bearer document = %q, want harbor", got)
	}

	// The list row carries it too, and the shelf reads the same field on both.
	list := func() []map[string]any {
		t.Helper()
		return decodeBody[struct {
			Documents []map[string]any `json:"documents"`
		}](t, w.do(t, http.MethodGet, "/api/v1/documents", "")).Documents
	}
	if rows := list(); len(rows) != 1 || rows[0]["origin"] != "harbor" {
		t.Errorf("listed documents = %v, want one with origin harbor", rows)
	}

	// A document added through the browser door belongs to no app.
	mine := w.do(t, http.MethodPost, "/api/v1/documents", `{"text": "Typed in Glimmer itself."}`)
	wantStatus(t, mine, http.StatusCreated)
	if got := decodeBody[documentJSON](t, mine).Origin; got != "" {
		t.Errorf("origin on a browser document = %q, want empty", got)
	}

	// Saving the same text from another app returns the existing document and its first origin.
	again := w.do(t, http.MethodPost, "/api/v1/documents",
		`{"text": "Harbor sent this sentence."}`, "Authorization", "Bearer "+inkToken)
	wantStatus(t, again, http.StatusOK)
	if got := decodeBody[documentJSON](t, again).Origin; got != "harbor" {
		t.Errorf("origin after another app sent the same text = %q, want harbor", got)
	}

	// A bad token is refused by the bearer header alone, even with a valid Tailscale login beside it.
	bad := w.do(t, http.MethodPost, "/api/v1/documents",
		`{"text": "Nobody sent this sentence."}`, "Authorization", "Bearer not-a-real-token")
	wantStatus(t, bad, http.StatusUnauthorized)
	if rows := list(); len(rows) != 2 {
		t.Errorf("documents after a refused bearer = %d, want 2", len(rows))
	}
}

func TestBadDocumentRequestsAreRefusedWithAReasonToActOn(t *testing.T) {
	w := newWorld(t)
	tests := []struct {
		name   string
		body   string
		status int
		inBody string
	}{
		{"no body", "", http.StatusBadRequest, "no body"},
		{"not JSON", "hello", http.StatusBadRequest, "not the JSON"},
		{"a field nobody knows", `{"txt": "hi"}`, http.StatusBadRequest, "unknown field"},
		{"two objects", `{"text":"Hi."}{"text":"Yo."}`, http.StatusBadRequest, "more than one"},
		{"nothing to read", `{"text": "   "}`, http.StatusBadRequest, "no text to read"},
		{"a link to this box", `{"url": "http://127.0.0.1:9/x"}`, http.StatusBadRequest, "not one this box fetches"},
		{"too large", `{"text": "` + strings.Repeat("a ", 5<<20) + `"}`, http.StatusRequestEntityTooLarge, "larger than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := w.do(t, http.MethodPost, "/api/v1/documents", tt.body)
			wantStatus(t, rec, tt.status)
			if msg := decodeBody[map[string]string](t, rec)["error"]; !strings.Contains(msg, tt.inBody) {
				t.Errorf("error = %q, want it to mention %q", msg, tt.inBody)
			}
		})
	}
}

func TestListingPagesThroughEveryDocumentOnce(t *testing.T) {
	w := newWorld(t)
	for _, text := range []string{"Alpha one.", "Bravo two.", "Charlie three.", "Delta four.", "Echo five."} {
		w.paste(t, text)
		time.Sleep(2 * time.Millisecond) // distinct created-at stamps, which is what the cursor orders by
	}

	var titles []string
	path := "/api/v1/documents?limit=2"
	for range 5 {
		page := decodeBody[struct {
			Documents  []map[string]any `json:"documents"`
			NextCursor *string          `json:"next_cursor"`
		}](t, w.do(t, http.MethodGet, path, ""))
		for _, d := range page.Documents {
			titles = append(titles, d["title"].(string))
		}
		if page.NextCursor == nil {
			break
		}
		path = "/api/v1/documents?limit=2&cursor=" + *page.NextCursor
	}

	if got := strings.Join(titles, ","); got != "Echo five.,Delta four.,Charlie three.,Bravo two.,Alpha one." {
		t.Errorf("paged through %s, want all five newest first, each once", got)
	}
	for _, bad := range []string{"limit=0", "limit=101", "limit=x", "cursor=!!", "cursor=" + "bm90LWEtY3Vyc29y"} {
		wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents?"+bad, ""), http.StatusBadRequest)
	}
}

func TestTheListSaysWhatIsNarratedAndWhereYouAre(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	row := func() map[string]any {
		page := decodeBody[struct {
			Documents []map[string]any `json:"documents"`
		}](t, w.do(t, http.MethodGet, "/api/v1/documents", ""))
		if len(page.Documents) != 1 {
			t.Fatalf("listed %d documents, want 1", len(page.Documents))
		}
		return page.Documents[0]
	}

	before := row()
	if before["narrated"] != float64(0) || before["duration_ms"] != nil || before["progress"] != nil || before["source"] != "paste" {
		t.Errorf("an unread, unnarrated document listed as %v", before)
	}
	chunks := before["chunks"].(float64)
	if chunks < 1 {
		t.Fatalf("chunks = %v, want at least 1", chunks)
	}

	w.narrateAndWait(t, id, `{}`)
	wantStatus(t, w.do(t, http.MethodPut, "/api/v1/documents/"+id+"/progress", `{"chunk": 1, "word": 0}`), http.StatusOK)

	after := row()
	if after["narrated"] != chunks {
		t.Errorf("narrated = %v, want all %v chunks", after["narrated"], chunks)
	}
	if ms, _ := after["duration_ms"].(float64); ms <= 0 {
		t.Errorf("duration_ms = %v, want a length once narrated", after["duration_ms"])
	}
	if p, _ := after["progress"].(map[string]any); p == nil || p["chunk"] != float64(1) {
		t.Errorf("progress = %v, want chunk 1", after["progress"])
	}
}

func TestAppearanceFollowsTheLibraryUnlessADocumentHasItsOwn(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	type look struct {
		Appearance map[string]any `json:"appearance"`
		Own        bool           `json:"own"`
	}
	get := func(path string) look { return decodeBody[look](t, w.do(t, http.MethodGet, path, "")) }
	const teal = `{"pill":"teal","typeface":"lexend","text_size":24,"line_height":1.9}`
	const rose = `{"pill":"rose","typeface":"serif","text_size":18,"line_height":1.5}`

	if got := get("/api/v1/appearance"); got.Appearance["pill"] != "amber" || got.Appearance["text_size"] != float64(20) {
		t.Errorf("a new library looks like %v, want the default", got.Appearance)
	}
	wantStatus(t, w.do(t, http.MethodPut, "/api/v1/appearance", teal), http.StatusOK)
	if got := get("/api/v1/documents/" + id + "/appearance"); got.Own || got.Appearance["pill"] != "teal" {
		t.Errorf("a document with no look of its own = %+v, want the library's, not own", got)
	}

	wantStatus(t, w.do(t, http.MethodPut, "/api/v1/documents/"+id+"/appearance", rose), http.StatusOK)
	if got := get("/api/v1/documents/" + id + "/appearance"); !got.Own || got.Appearance["pill"] != "rose" {
		t.Errorf("a document with its own look = %+v", got)
	}
	if got := get("/api/v1/appearance"); got.Appearance["pill"] != "teal" {
		t.Errorf("the library's look changed to %v when one document's did", got.Appearance)
	}

	back := decodeBody[look](t, w.do(t, http.MethodDelete, "/api/v1/documents/"+id+"/appearance", ""))
	if back.Own || back.Appearance["pill"] != "teal" {
		t.Errorf("after clearing = %+v, want the library's look again", back)
	}

	for name, body := range map[string]string{
		"an unknown color": `{"pill":"magenta","typeface":"lexend","text_size":24,"line_height":1.9}`,
		"a missing field":  `{"pill":"teal"}`,
		"an extra field":   `{"pill":"teal","typeface":"lexend","text_size":24,"line_height":1.9,"x":1}`,
	} {
		if rec := w.do(t, http.MethodPut, "/api/v1/appearance", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, rec.Code)
		}
	}
	missing := "/api/v1/documents/0123456789abcdef/appearance"
	wantStatus(t, w.do(t, http.MethodGet, missing, ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodPut, missing, rose), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodDelete, missing, ""), http.StatusNotFound)

	// Deleting a document takes its own look with it.
	wantStatus(t, w.do(t, http.MethodPut, "/api/v1/documents/"+id+"/appearance", rose), http.StatusOK)
	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/documents/"+id+"?confirm=1", ""), http.StatusNoContent)
	if _, err := w.store.DocAppearance(t.Context(), id); err == nil {
		t.Error("a deleted document left its appearance behind")
	}
}

func TestADocumentIsReadInTheVoiceItWasLastNarratedIn(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	voiceOf := func(path string) string {
		doc := decodeBody[map[string]any](t, w.do(t, http.MethodGet, path, ""))
		v, _ := doc["voice"].(string)
		return v
	}
	if got := voiceOf("/api/v1/documents/" + id); got != "af_heart" {
		t.Fatalf("a document nobody narrated has voice %q, want the default", got)
	}

	w.narrateAndWait(t, id, `{}`)
	w.narrateAndWait(t, id, `{"voice": "am_adam"}`)
	if got := voiceOf("/api/v1/documents/" + id); got != "am_adam" {
		t.Errorf("after narrating in am_adam the document's voice is %q", got)
	}

	// Naming no voice asks for the document's own, and naming one still gets that one.
	own := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", ""))
	if own["voice"] != "am_adam" {
		t.Errorf("the timeline of a document read by am_adam is in %v", own["voice"])
	}
	named := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline?voice=af_heart", ""))
	if named["voice"] != "af_heart" {
		t.Errorf("an explicit voice was not honoured: %v", named["voice"])
	}

	// The list counts what is recorded in that voice, not in the default.
	page := decodeBody[struct {
		Documents []map[string]any `json:"documents"`
	}](t, w.do(t, http.MethodGet, "/api/v1/documents", ""))
	if row := page.Documents[0]; row["narrated"] != row["chunks"] {
		t.Errorf("the list shows %v of %v chunks narrated after narrating all of them", row["narrated"], row["chunks"])
	}

	// A document narrated only in another voice is finished too: the list measures it in its own voice (D30),
	// which is the case a list fixed to Heart cannot pass.
	only := w.paste(t, "The other book says a different thing. And then it stops.")["id"].(string)
	w.narrateAndWait(t, only, `{"voice": "am_adam"}`)
	var alone map[string]any
	for _, r := range decodeBody[struct {
		Documents []map[string]any `json:"documents"`
	}](t, w.do(t, http.MethodGet, "/api/v1/documents", "")).Documents {
		if r["id"] == only {
			alone = r
		}
	}
	if alone == nil {
		t.Fatal("the book read in am_adam is not in the list")
	}
	if alone["narrated"] != alone["chunks"] || alone["duration_ms"] == nil {
		t.Errorf("a book read only in am_adam lists as %v of %v with duration %v",
			alone["narrated"], alone["chunks"], alone["duration_ms"])
	}
}

func TestChaptersAreNarratedAndFoundOneAtATime(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)

	// Narrate only the second chapter.
	if job := w.narrateAndWait(t, id, `{"chapter": 1}`); job["state"] != "done" {
		t.Fatalf("job = %v", job)
	}
	type chapters struct {
		Chapters []struct {
			Idx, Chunks, Narrated int
			DurationMS            int `json:"duration_ms"`
		} `json:"chapters"`
	}
	got := decodeBody[chapters](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/narration", ""))
	if len(got.Chapters) != 2 {
		t.Fatalf("narration lists %d chapters, want 2", len(got.Chapters))
	}
	if c := got.Chapters[0]; c.Narrated != 0 || c.Chunks != 2 || c.DurationMS != 0 {
		t.Errorf("chapter 0 = %+v, want 2 chunks and none narrated", c)
	}
	if c := got.Chapters[1]; c.Narrated != 3 || c.Chunks != 3 || c.DurationMS <= 0 {
		t.Errorf("chapter 1 = %+v, want all 3 chunks narrated with a length", c)
	}

	// The timeline of a chapter holds only that chapter's words, and its chunks keep the document's numbering.
	tl := decodeBody[struct {
		Chunks, Narrated int
		Words            [][6]int
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline?chapter=1", ""))
	if tl.Chunks != 3 || tl.Narrated != 3 || len(tl.Words) != 6 || tl.Words[0][4] != 2 {
		t.Errorf("chapter 1 timeline = %+v, want 3 sentences of 6 words, the first being sentence 2 of the document", tl)
	}

	// A chapter's text comes with its timeline on request, and the whole book can be left out of the document.
	whole := decodeBody[struct{ Text string }](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""))
	slim := decodeBody[struct{ Text string }](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"?text=none", ""))
	if whole.Text == "" || slim.Text != "" {
		t.Errorf("text=none: whole book has %d bytes, slim one has %d", len(whole.Text), len(slim.Text))
	}
	plain := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline?chapter=1", ""))
	if _, has := plain["text"]; has {
		t.Errorf("a timeline sends text only when asked, got %v", plain["text"])
	}
	withText := decodeBody[struct {
		Text      string
		TextStart int `json:"text_start"`
		Words     [][6]int
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline?chapter=1&text=1", ""))
	first := withText.Words[0]
	if withText.Text == "" || withText.TextStart <= 0 || withText.TextStart+len(withText.Text) > len(whole.Text) ||
		whole.Text[withText.TextStart:withText.TextStart+len(withText.Text)] != withText.Text ||
		first[0] < withText.TextStart || first[1] > withText.TextStart+len(withText.Text) {
		t.Errorf("chapter text %q at %d does not line up with the words and the document", withText.Text, withText.TextStart)
	}

	// A position remembers which chapter it is in.
	wantStatus(t, w.do(t, http.MethodPut, "/api/v1/documents/"+id+"/progress", `{"chunk": 3, "word": 1}`), http.StatusOK)
	doc := decodeBody[struct {
		Progress struct{ Chunk, Chapter, Word int }
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""))
	if p := doc.Progress; p.Chunk != 3 || p.Chapter != 1 || p.Word != 1 {
		t.Errorf("progress = %+v, want sentence 3 of chapter 1", p)
	}
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents/0123456789abcdee/narration", ""), http.StatusNotFound)
}

func TestDeletingNeedsConfirmationAndSaysWhatItWouldRemove(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)

	rec := w.do(t, http.MethodDelete, "/api/v1/documents/"+id, "")
	wantStatus(t, rec, http.StatusConflict)
	body := decodeBody[map[string]any](t, rec)
	if would := body["would_remove"].(map[string]any); would["chunks"] != float64(3) || would["words"] != float64(13) {
		t.Errorf("would_remove = %v", would)
	}
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""), http.StatusOK)

	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/documents/"+id+"?confirm=1", ""), http.StatusNoContent)
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/documents/"+id+"?confirm=1", ""), http.StatusNotFound)
}

func TestNarrateTakesDefaultsAndRefusesWhatCouldNeverWork(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	path := "/api/v1/documents/" + id + "/narrate"

	// No body at all, and an empty object, both mean "the default voice".
	first := w.do(t, http.MethodPost, path, "")
	wantStatus(t, first, http.StatusAccepted)
	job := decodeBody[struct {
		Job     map[string]any `json:"job"`
		Created bool           `json:"created"`
	}](t, first)
	if job.Job["voice"] != narrate.DefaultVoice || job.Job["model"] != narrate.DefaultModel || !job.Created {
		t.Errorf("job = %v, want the defaults and created", job)
	}
	if loc := first.Header().Get("Location"); loc != "/api/v1/jobs/"+job.Job["id"].(string) {
		t.Errorf("Location = %q", loc)
	}

	for name, tt := range map[string]struct {
		path, body string
		status     int
	}{
		"a model nobody serves":     {path, `{"model":"nobody"}`, http.StatusBadRequest},
		"a voice name with a slash": {path, `{"voice":"../etc"}`, http.StatusBadRequest},
		"a negative chapter":        {path, `{"chapter":-1}`, http.StatusBadRequest},
		"a chapter that is not":     {path, `{"chapter":4}`, http.StatusBadRequest},
		"an unknown field":          {path, `{"speed":2}`, http.StatusBadRequest},
		"a missing document":        {"/api/v1/documents/0123456789abcdef/narrate", `{}`, http.StatusNotFound},
	} {
		if rec := w.do(t, http.MethodPost, tt.path, tt.body); rec.Code != tt.status {
			t.Errorf("%s: status = %d, want %d (%s)", name, rec.Code, tt.status, rec.Body.String())
		}
	}
}

func TestFromTextToAudioYouCanSeekInto(t *testing.T) {
	w := newWorld(t)
	doc := w.paste(t, sampleText)
	id := doc["id"].(string)

	job := w.narrateAndWait(t, id, `{}`)
	if job["state"] != "done" || job["done"] != float64(3) || job["total"] != float64(3) {
		t.Fatalf("job = %v", job)
	}
	// Asking again after it finished queues a fresh job, which finds every sentence in the vault and spends
	// nothing.
	spent := len(w.box.spoken)
	w.narrateAndWait(t, id, `{}`)
	if len(w.box.spoken) != spent {
		t.Errorf("narrating a finished document again made %d more synthesis calls", len(w.box.spoken)-spent)
	}

	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", "")
	wantStatus(t, rec, http.StatusOK)
	tl := decodeBody[struct {
		Ready      bool        `json:"ready"`
		Narrated   int         `json:"narrated"`
		Chunks     int         `json:"chunks"`
		DurationMS int         `json:"duration_ms"`
		Audio      string      `json:"audio"`
		AudioBytes int         `json:"audio_bytes"`
		Words      [][6]int    `json:"words"`
		Chapter    chapterJSON `json:"chapter"`
	}](t, rec)
	if !tl.Ready || tl.Narrated != 3 || tl.Chunks != 3 || len(tl.Words) != 13 || tl.DurationMS != 1300 {
		t.Fatalf("timeline = %+v", tl)
	}
	// The word arrays slice the document's own text.
	var words []string
	for _, word := range tl.Words {
		words = append(words, sampleText[word[0]:word[1]])
	}
	if got := strings.Join(words, " "); got != strings.Join(strings.Fields(sampleText), " ") {
		t.Errorf("words = %q", got)
	}
	if tl.Words[12][3] != 1300 {
		t.Errorf("the last word ends at %d ms, want 1300", tl.Words[12][3])
	}

	// The audio is the chapter, served with ranges: a seek is a byte offset, not a download.
	const whole = "[The curb was wet.][The bus was already pulling away.][She ran anyway.]"
	full := w.do(t, http.MethodGet, tl.Audio, "")
	wantStatus(t, full, http.StatusOK)
	if full.Body.String() != whole || tl.AudioBytes != len(whole) {
		t.Errorf("audio = %q (%d bytes), want %q", full.Body.String(), tl.AudioBytes, whole)
	}
	if got := full.Header().Get("Content-Type"); got != "audio/mpeg" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := full.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges = %q, want bytes", got)
	}
	if got := full.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") || !strings.Contains(got, "private") {
		t.Errorf("Cache-Control = %q, want private and immutable for a content-addressed file", got)
	}
	part := w.do(t, http.MethodGet, tl.Audio, "", "Range", "bytes=19-30")
	wantStatus(t, part, http.StatusPartialContent)
	if part.Body.String() != whole[19:31] {
		t.Errorf("range = %q, want %q", part.Body.String(), whole[19:31])
	}
}

func TestThePositionIsKeptAndShownWithTheDocument(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	path := "/api/v1/documents/" + id + "/progress"

	wantStatus(t, w.do(t, http.MethodPut, path, `{"chunk":1,"word":4}`), http.StatusOK)
	wantStatus(t, w.do(t, http.MethodPut, path, `{"chunk":2,"word":0}`), http.StatusOK)

	doc := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""))
	progress := doc["progress"].(map[string]any)
	if progress["chunk"] != float64(2) || progress["word"] != float64(0) {
		t.Errorf("progress = %v, want the last save", progress)
	}
	for name, body := range map[string]string{"no chunk": `{"word":1}`, "negative": `{"chunk":-1,"word":0}`, "not a number": `{"chunk":"a","word":0}`} {
		if rec := w.do(t, http.MethodPut, path, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, rec.Code)
		}
	}
	wantStatus(t, w.do(t, http.MethodPut, path, `{"chunk":99,"word":0}`), http.StatusNotFound)
}

func TestTheCatalogueSaysWhatIsAvailableAndWhyWhenTheBoxIsAsleep(t *testing.T) {
	w := newWorld(t)

	rec := w.do(t, http.MethodGet, "/api/v1/voices", "")
	wantStatus(t, rec, http.StatusOK)
	cat := decodeBody[struct {
		Models []struct {
			ID           string   `json:"id"`
			Timings      string   `json:"timings"`
			DefaultVoice string   `json:"default_voice"`
			Voices       []string `json:"voices"`
			Entries      []struct {
				Name        string `json:"name"`
				Online      bool   `json:"online"`
				Failures    int    `json:"failures"`
				OpenUntil   any    `json:"open_until"`
				Granularity string `json:"granularity"`
			} `json:"entries"`
		} `json:"models"`
	}](t, rec)
	if len(cat.Models) != 1 || cat.Models[0].ID != "kokoro-82m" || cat.Models[0].Timings != "word" ||
		cat.Models[0].DefaultVoice != "af_heart" || len(cat.Models[0].Voices) != 2 ||
		cat.Models[0].Entries[0].Name != "fake-box" || cat.Models[0].Entries[0].Granularity != "sentence" ||
		!cat.Models[0].Entries[0].Online || cat.Models[0].Entries[0].Failures != 0 ||
		cat.Models[0].Entries[0].OpenUntil != nil {
		t.Fatalf("catalogue = %+v", cat)
	}

	w.box.voiceEr = errors.New("connection refused")
	rec = w.do(t, http.MethodGet, "/api/v1/voices", "")
	wantStatus(t, rec, http.StatusOK)
	if !bytes.Contains(rec.Body.Bytes(), []byte("voices_error")) {
		t.Errorf("a box that cannot list its voices left no reason in the answer: %s", rec.Body.String())
	}
}

func TestTheCatalogueSaysWhenABoxIsAsleepEvenWithAnUntrippedBreaker(t *testing.T) {
	w := newWorld(t)
	w.box.mu.Lock()
	w.box.asleep = true
	w.box.mu.Unlock()

	rec := w.do(t, http.MethodGet, "/api/v1/voices", "")
	wantStatus(t, rec, http.StatusOK)
	cat := decodeBody[struct {
		Models []struct {
			Entries []struct {
				Online    bool `json:"online"`
				Failures  int  `json:"failures"`
				OpenUntil any  `json:"open_until"`
			} `json:"entries"`
		} `json:"models"`
	}](t, rec)
	if len(cat.Models) != 1 || len(cat.Models[0].Entries) != 1 {
		t.Fatalf("catalogue = %+v", cat)
	}
	e := cat.Models[0].Entries[0]
	if e.Online {
		t.Error("a box that did not answer its probe is reported online")
	}
	if e.Failures != 0 || e.OpenUntil != nil {
		t.Errorf("the status probe touched the breaker: %+v", e)
	}
}

func TestANarrationCanAskForThePaidVoiceExplicitly(t *testing.T) {
	paid := &fakePaid{}
	w := newWorldWithExtra(t, true, paid)

	sys := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/system", ""))
	if sys["paid_voice"] != true {
		t.Errorf("paid_voice = %v, want true with a chapter entry configured", sys["paid_voice"])
	}

	id := w.paste(t, "The curb was wet. The bus was already pulling away.")["id"].(string)
	job := w.narrateAndWait(t, id, `{"route":"paid"}`)
	if job["state"] != "done" || job["route"] != "paid" {
		t.Fatalf("job = %v, want done on the paid route", job)
	}
	if paid.callCount() != 1 {
		t.Errorf("paid entry was asked %d time(s), want one chapter", paid.callCount())
	}
	w.box.mu.Lock()
	spoken := len(w.box.spoken)
	w.box.mu.Unlock()
	if spoken != 0 {
		t.Errorf("the box was asked to speak %d time(s) during an explicit paid job", spoken)
	}
	tl := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", ""))
	if audio, _ := tl["audio"].(string); len(audio) < len("/audio/rendition/") || audio[:len("/audio/rendition/")] != "/audio/rendition/" {
		t.Errorf("timeline audio = %v, want a rendition URL", tl["audio"])
	}
	doc := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""))
	if spent, _ := doc["spent_micro_usd"].(float64); spent <= 0 {
		t.Errorf("spent_micro_usd = %v, want the paid chapter priced", doc["spent_micro_usd"])
	}
}

func TestThePaidRouteIsRefusedWithoutAPaidEntryAndUnknownRoutesAreRefused(t *testing.T) {
	w := newWorld(t)
	sys := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/system", ""))
	if sys["paid_voice"] != false {
		t.Errorf("paid_voice = %v, want false with only a sentence box", sys["paid_voice"])
	}
	id := w.paste(t, "One sentence only.")["id"].(string)

	for _, body := range []string{`{"route":"paid"}`, `{"route":"free"}`, `{"route":7}`} {
		rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("narrate %s: status = %d, want 400\n%s", body, rec.Code, rec.Body.String())
		}
	}
}

func TestAFreshNarrationNeedsAChapterAndChangesTheTimeline(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, "The curb was wet. The bus was already pulling away.")["id"].(string)
	w.narrateAndWait(t, id, `{}`)
	before := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", ""))

	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", `{"fresh":true}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("fresh without a chapter: status = %d, want 400\n%s", rec.Code, rec.Body.String())
	}
	job := w.narrateAndWait(t, id, `{"chapter":0,"fresh":true}`)
	if job["state"] != "done" || job["fresh"] != true {
		t.Fatalf("fresh job = %v", job)
	}
	after := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", ""))
	if before["audio"] == after["audio"] || after["audio"] == nil {
		t.Errorf("timeline audio = %v, before %v; want a new take", after["audio"], before["audio"])
	}
}

func TestUnknownRoutesAnswerInTheLanguageTheClientIsSpeaking(t *testing.T) {
	w := newWorld(t)

	rec := w.do(t, http.MethodGet, "/api/v1/nonsense", "")
	wantStatus(t, rec, http.StatusNotFound)
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q: an API client got the player's HTML", got)
	}
	rec = w.do(t, http.MethodPatch, "/api/v1/documents", "")
	wantStatus(t, rec, http.StatusMethodNotAllowed)
	if rec.Header().Get("Allow") == "" {
		t.Error("a 405 without an Allow header")
	}
	wantStatus(t, w.do(t, http.MethodGet, "/audio/assembly/not-hex", ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodGet, "/audio/assembly/"+strings.Repeat("0", 64), ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodGet, "/audio/segment/"+strings.Repeat("0", 64), ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/jobs/nope", ""), http.StatusNotFound)
}

func TestASegmentCanBeInspectedAndHeard(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, "One sentence only.")["id"].(string)
	w.narrateAndWait(t, id, `{}`)

	segID := narrate.SegmentID("One sentence only.", narrate.SegmentSpecJSON(narrate.DefaultModel, narrate.DefaultVoice))
	rec := w.do(t, http.MethodGet, "/api/v1/segments/"+segID, "")
	wantStatus(t, rec, http.StatusOK)
	got := decodeBody[map[string]any](t, rec)
	spec := got["spec"].(map[string]any)
	if got["duration_ms"] != float64(300) || got["timing"] != "word" || spec["voice"] != "af_heart" || spec["format"] != "mp3" {
		t.Errorf("segment = %v", got)
	}
	audio := w.do(t, http.MethodGet, "/audio/segment/"+segID, "")
	wantStatus(t, audio, http.StatusOK)
	if audio.Body.String() != "[One sentence only.]" {
		t.Errorf("segment audio = %q", audio.Body.String())
	}
}

func TestInternalErrorsDoNotLeakTheirDetail(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	// Close the database under the handler: the next query fails for a reason that is the operator's to read.
	_ = w.store.Close()

	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id, "")

	wantStatus(t, rec, http.StatusInternalServerError)
	if msg := decodeBody[map[string]string](t, rec)["error"]; strings.Contains(msg, "sql") || strings.Contains(msg, "closed") {
		t.Errorf("the 500 leaked internals: %q", msg)
	}
}

// A chapter recorded whole by the paid fallback is served from its own URL, in parts when it had to be split,
// with one continuous word clock across them. The pipeline that writes it is tested in internal/narrate; this
// is the API half, so the test puts the rows in the same store and checks what the player would be handed.
func TestAChapterRecordedInPartsIsServedAsPartsOnOneClock(t *testing.T) {
	w := newWorld(t)
	Pasted := w.paste(t, "One sentence. Another sentence.")
	id := Pasted["id"].(string)
	chapters, err := w.store.Chapters(t.Context(), id)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	chunks, err := w.store.Chunks(t.Context(), id, 0)
	if err != nil || len(chunks) == 0 {
		t.Fatalf("chunks = %v, %v", chunks, err)
	}

	spec := narrate.SegmentSpecJSON(narrate.DefaultModel, narrate.DefaultVoice)
	ids := []string{strings.Repeat("a", 64), strings.Repeat("b", 64)}
	for part, audioID := range ids {
		timing, _ := json.Marshal([]narrate.Word{{
			Start: chunks[0].Start, End: chunks[0].End, StartMS: 0, EndMS: 400,
			Chunk: chunks[0].Idx, Index: 0,
		}})
		if err := w.store.PutRendition(t.Context(), store.Rendition{
			ID: audioID, ChapterID: chapters[0].ID, SpecJSON: spec, Part: part, PartsTotal: len(ids),
			AudioPath: "audio/renditions/" + audioID + ".mp3", Bytes: 12, DurationMS: 400 + part*100,
			SampleRate: 24000, Channels: 1, TimingJSON: string(timing), TimingKind: "word",
			Engine: "kokoro", Model: narrate.DefaultModel, Voice: narrate.DefaultVoice,
		}, time.Now()); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(w.dir, "audio", "renditions", audioID+".mp3")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fake-mp3-"+audioID[:1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	timeline := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", ""))
	if timeline["audio"] != "/audio/rendition/"+ids[0] {
		t.Errorf("audio = %v, want the first part", timeline["audio"])
	}
	parts, _ := timeline["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("parts = %v, want two", timeline["parts"])
	}
	second := parts[1].(map[string]any)
	if second["audio"] != "/audio/rendition/"+ids[1] {
		t.Errorf("second part = %v", second)
	}
	if timeline["duration_ms"] != float64(900) {
		t.Errorf("duration = %v, want the parts added together", timeline["duration_ms"])
	}
	if timeline["narrated"] != timeline["chunks"] || timeline["ready"] != true {
		t.Errorf("narrated = %v of %v, ready = %v", timeline["narrated"], timeline["chunks"], timeline["ready"])
	}
	// The second part's word is shifted by the first part's length, so the player has one clock.
	words, _ := timeline["words"].([]any)
	if len(words) != 2 {
		t.Fatalf("words = %v", timeline["words"])
	}
	if got := words[1].([]any)[2]; got != float64(400) {
		t.Errorf("second part's first word starts at %v ms, want 400", got)
	}

	for i, audioID := range ids {
		rec := w.do(t, http.MethodGet, "/audio/rendition/"+audioID, "")
		wantStatus(t, rec, http.StatusOK)
		if rec.Body.String() != "fake-mp3-"+audioID[:1] {
			t.Errorf("part %d audio body = %q", i, rec.Body.String())
		}
	}
	rangeRec := w.do(t, http.MethodGet, "/audio/rendition/"+ids[1], "", "Range", "bytes=0-3")
	wantStatus(t, rangeRec, http.StatusPartialContent)
	if rangeRec.Body.String() != "fake" {
		t.Errorf("range body = %q", rangeRec.Body.String())
	}

	wantStatus(t, w.do(t, http.MethodGet, "/audio/rendition/not-hex", ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodGet, "/audio/rendition/"+strings.Repeat("0", 64), ""), http.StatusNotFound)
}

// What the paid fallback charged is a fact about the recording, so it comes back with the book that holds it
// and with the chapter that was recorded (D36). No API assembles audio here: the rows are the whole statement.
func TestWhatTheProviderChargedIsOnTheBookAndItsChapter(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	chapters, err := w.store.Chapters(t.Context(), id)
	if err != nil || len(chapters) < 2 {
		t.Fatalf("chapters = %v, %v", chapters, err)
	}
	if err := w.store.PutRendition(t.Context(), store.Rendition{
		ID: strings.Repeat("c", 64), ChapterID: chapters[0].ID, Part: 0, PartsTotal: 1,
		SpecJSON:  narrate.SegmentSpecJSON(narrate.DefaultModel, narrate.DefaultVoice),
		AudioPath: "audio/renditions/paid.mp3", Bytes: 8, DurationMS: 400, CostMicros: 80_000,
		SampleRate: 24000, Channels: 1, TimingJSON: "[]", TimingKind: "word",
		Engine: "kokoro", Model: narrate.DefaultModel, Voice: narrate.DefaultVoice,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}

	doc := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id, ""))
	if doc["spent_micro_usd"] != float64(80_000) {
		t.Errorf("document spent_micro_usd = %v, want 80000", doc["spent_micro_usd"])
	}

	list := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents", ""))
	items, _ := list["documents"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["spent_micro_usd"] != float64(80_000) {
		t.Errorf("shelf = %v, want the same 80000", list["documents"])
	}

	narration := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/narration", ""))
	per, _ := narration["chapters"].([]any)
	if len(per) != len(chapters) {
		t.Fatalf("chapters = %v, want %d", narration["chapters"], len(chapters))
	}
	if first := per[0].(map[string]any); first["spent_micro_usd"] != float64(80_000) {
		t.Errorf("chapter spent_micro_usd = %v, want 80000", first["spent_micro_usd"])
	}
	if second := per[1].(map[string]any); second["spent_micro_usd"] != float64(0) {
		t.Errorf("an untouched chapter spent %v, want 0", second["spent_micro_usd"])
	}
}

// A bookmark is a sentence and a word, the same coordinate space a reading position uses (D37). It comes
// back in document order with the chapter its sentence is in, and a sentence the document does not have is
// refused the way a position is.
func TestABookmarkRoundTripsAndListsInDocumentOrder(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)

	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/bookmarks", `{"chunk": 3, "word": 1}`)
	wantStatus(t, rec, http.StatusCreated)
	first := decodeBody[bookmarkJSON](t, rec)
	if first.Chunk != 3 || first.Chapter != 1 || first.Word != 1 || first.Note != "" || first.ID == "" {
		t.Fatalf("bookmark = %+v, want sentence 3 of chapter 1, no note, an id", first)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/v1/bookmarks/"+first.ID {
		t.Errorf("Location = %q", loc)
	}

	// Made out of document order, listed in it.
	rec = w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/bookmarks", `{"chunk": 0, "word": 0}`)
	wantStatus(t, rec, http.StatusCreated)

	list := decodeBody[struct {
		Bookmarks []bookmarkJSON `json:"bookmarks"`
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/bookmarks", ""))
	if len(list.Bookmarks) != 2 || list.Bookmarks[0].Chunk != 0 || list.Bookmarks[1].Chunk != 3 {
		t.Fatalf("bookmarks = %+v, want sentence 0 then sentence 3", list.Bookmarks)
	}

	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/bookmarks/"+first.ID, ""), http.StatusNoContent)
	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/bookmarks/"+first.ID, ""), http.StatusNotFound)

	list = decodeBody[struct {
		Bookmarks []bookmarkJSON `json:"bookmarks"`
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/bookmarks", ""))
	if len(list.Bookmarks) != 1 || list.Bookmarks[0].Chunk != 0 {
		t.Errorf("after delete = %+v, want the sentence-0 bookmark alone", list.Bookmarks)
	}
}

func TestABookmarkRefusesABadSentenceNoteOrBody(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	path := "/api/v1/documents/" + id + "/bookmarks"

	for _, body := range []string{
		`{}`,
		`{"chunk": -1, "word": 0}`,
		`{"chunk": 0, "word": -2}`,
		`{"chunk": "one", "word": 0}`,
	} {
		wantStatus(t, w.do(t, http.MethodPost, path, body), http.StatusBadRequest)
	}
	// A sentence the document does not have is a 404, not a bookmark nobody can reach.
	wantStatus(t, w.do(t, http.MethodPost, path, `{"chunk": 99, "word": 0}`), http.StatusNotFound)
	// A note past the bound is refused rather than stored truncated.
	wantStatus(t, w.do(t, http.MethodPost, path,
		`{"chunk": 0, "word": 0, "note": "`+strings.Repeat("x", maxBookmarkNote+1)+`"}`), http.StatusBadRequest)
	// A document that is not there, and an id that could never be one.
	wantStatus(t, w.do(t, http.MethodGet, "/api/v1/documents/nope/bookmarks", ""), http.StatusNotFound)
	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/bookmarks/xyzzy", ""), http.StatusNotFound)
}

// Deleting a document takes its bookmarks with it, as it does its position.
func TestDeletingADocumentDeletesItsBookmarks(t *testing.T) {
	w := newWorld(t)
	id := w.twoChapters(t)
	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/bookmarks", `{"chunk": 0, "word": 0}`)
	wantStatus(t, rec, http.StatusCreated)
	b := decodeBody[bookmarkJSON](t, rec)

	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/documents/"+id+"?confirm=1", ""), http.StatusNoContent)
	if _, err := w.store.Bookmarks(t.Context(), id); err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if err := w.store.DeleteBookmark(t.Context(), b.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("bookmark survived its document: %v", err)
	}
}

func TestStoppingAQueuedJobEndsItAndTheNextAskIsANewJob(t *testing.T) {
	w := newWorldWith(t, false)
	id := w.twoChapters(t)

	rec := w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", "")
	wantStatus(t, rec, http.StatusAccepted)
	started := decodeBody[struct {
		Job map[string]any `json:"job"`
	}](t, rec).Job
	jobID := started["id"].(string)
	if started["state"] != "queued" {
		t.Fatalf("a job with no worker = %v, want it queued", started)
	}

	rec = w.do(t, http.MethodPost, "/api/v1/jobs/"+jobID+"/cancel", "")
	wantStatus(t, rec, http.StatusOK)
	stopped := decodeBody[struct {
		Job map[string]any `json:"job"`
	}](t, rec).Job
	if stopped["state"] != "cancelled" {
		t.Errorf("stopped job = %v, want it cancelled", stopped)
	}
	if stopped["last_error"] != "" {
		t.Errorf("stopped job's reason = %v, want none: stopping is not failing", stopped["last_error"])
	}
	if stopped["finished_at"] == nil {
		t.Error("stopped job has no finish time")
	}
	// A whole-book job has no chapter, which is how a client knows what was stopped.
	if stopped["chapter"] != nil {
		t.Errorf("cancelled job's chapter = %v, want null for a whole-book job", stopped["chapter"])
	}

	rec = w.do(t, http.MethodPost, "/api/v1/jobs/"+jobID+"/cancel", "")
	wantStatus(t, rec, http.StatusOK)
	if again := decodeBody[struct {
		Job map[string]any `json:"job"`
	}](t, rec).Job; again["state"] != "cancelled" {
		t.Errorf("the second stop = %v, want the same cancelled job", again)
	}

	// The same request again is a new job, because the stopped one is finished as far as the queue is concerned.
	rec = w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", "")
	wantStatus(t, rec, http.StatusAccepted)
	if fresh := decodeBody[struct {
		Job map[string]any `json:"job"`
	}](t, rec).Job; fresh["id"] == jobID {
		t.Error("asking again returned the stopped job")
	}

	rec = w.do(t, http.MethodPost, "/api/v1/jobs/0123456789abcdef/cancel", "")
	wantStatus(t, rec, http.StatusNotFound)
}

func TestStoppingAFinishedJobIsRefusedRatherThanForgotten(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	done := w.narrateAndWait(t, id, "")

	rec := w.do(t, http.MethodPost, "/api/v1/jobs/"+done["id"].(string)+"/cancel", "")

	wantStatus(t, rec, http.StatusConflict)
	if got := decodeBody[map[string]string](t, rec)["error"]; !strings.Contains(got, "already finished") {
		t.Errorf("refusal = %q, want it to say the narration has already finished", got)
	}
	if after := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/jobs/"+done["id"].(string), "")); after["state"] != "done" {
		t.Errorf("a finished job after a refused stop = %v, want it left done", after["state"])
	}
}

func TestADocumentsJobsAreTheOnesStillRunning(t *testing.T) {
	w := newWorldWith(t, false)
	id := w.twoChapters(t)

	// Nothing narrating yet: an empty list, not an error, because that is the normal answer.
	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/jobs", "")
	wantStatus(t, rec, http.StatusOK)
	if jobs := decodeBody[struct {
		Jobs []map[string]any `json:"jobs"`
	}](t, rec).Jobs; len(jobs) != 0 {
		t.Errorf("jobs = %v, want none", jobs)
	}
	rec = w.do(t, http.MethodGet, "/api/v1/documents/ffffffffffffffff/jobs", "")
	wantStatus(t, rec, http.StatusNotFound)

	// A whole-book job and a chapter job, the latter newer: a player adopts the first one it is given.
	for _, body := range []string{"", `{"chapter":1}`} {
		rec = w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", body)
		wantStatus(t, rec, http.StatusAccepted)
	}
	rec = w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/jobs", "")
	wantStatus(t, rec, http.StatusOK)
	jobs := decodeBody[struct {
		Jobs []map[string]any `json:"jobs"`
	}](t, rec).Jobs
	if len(jobs) != 2 {
		t.Fatalf("jobs = %v, want both", jobs)
	}
	// Both requests land in the same millisecond, so which is "newest" is the id, not the order they were made
	// in. The store test covers newest-first with times that differ; here the set is what matters.
	var whole, chapter string
	for _, j := range jobs {
		if j["chapter"] == nil {
			whole = j["id"].(string)
		} else if j["chapter"] == float64(1) {
			chapter = j["id"].(string)
		}
	}
	if whole == "" || chapter == "" {
		t.Fatalf("jobs = %v, want a whole-book job and a chapter 1 job", jobs)
	}

	// A job that has finished is not in the answer: the list is what is still to come.
	rec = w.do(t, http.MethodPost, "/api/v1/jobs/"+whole+"/cancel", "")
	wantStatus(t, rec, http.StatusOK)
	rec = w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/jobs", "")
	wantStatus(t, rec, http.StatusOK)
	if left := decodeBody[struct {
		Jobs []map[string]any `json:"jobs"`
	}](t, rec).Jobs; len(left) != 1 || left[0]["id"] == whole {
		t.Errorf("jobs after a stop = %v, want only the chapter job", left)
	}
}

func TestATimelineSaysWhereAnUnrecordedChapterStarts(t *testing.T) {
	w := newWorldWith(t, false)
	id := w.twoChapters(t)

	// Nothing is recorded, so there are no words to point at; the chapter's first sentence is what a client
	// needs to remember that she is here (#48).
	rec := w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline?chapter=1", "")
	wantStatus(t, rec, http.StatusOK)
	tl := decodeBody[struct {
		Chunks     int   `json:"chunks"`
		FirstChunk int   `json:"first_chunk"`
		Words      []any `json:"words"`
	}](t, rec)
	if len(tl.Words) != 0 {
		t.Fatalf("words = %v, want none before anything is recorded", tl.Words)
	}
	// Chapter 1 is "Beta one. Beta two. Beta three.", whose first sentence is the third chunk of the document.
	if tl.FirstChunk != 2 {
		t.Errorf("first_chunk = %d, want 2, the index of the chapter's first sentence", tl.FirstChunk)
	}
	// And a position saved there answers with the chapter it belongs to, which is what makes the write useful.
	rec = w.do(t, http.MethodPut, "/api/v1/documents/"+id+"/progress", `{"chunk":2,"word":0}`)
	wantStatus(t, rec, http.StatusOK)
	if pos := decodeBody[map[string]any](t, rec); pos["chapter"] != float64(1) {
		t.Errorf("saved position = %v, want it in chapter 1", pos)
	}
}

func TestTheLibrarysJobsAreEveryBooksStillRunning(t *testing.T) {
	w := newWorldWith(t, false)

	// A quiet box answers an empty list, not an error and not null.
	rec := w.do(t, http.MethodGet, "/api/v1/jobs", "")
	wantStatus(t, rec, http.StatusOK)
	if got := rec.Body.String(); !strings.Contains(got, `"jobs":[]`) {
		t.Fatalf("a quiet box answered %s, want an empty list", got)
	}

	id := w.twoChapters(t)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/documents/"+id+"/narrate", ""), http.StatusAccepted)

	rec = w.do(t, http.MethodGet, "/api/v1/jobs", "")
	wantStatus(t, rec, http.StatusOK)
	jobs := decodeBody[struct {
		Jobs []map[string]any `json:"jobs"`
	}](t, rec).Jobs
	if len(jobs) != 1 || jobs[0]["document"] != id {
		t.Fatalf("jobs = %v, want the one for %s", jobs, id)
	}
}

// A file she uploads is kept, so a parse can be corrected later without asking for it again (#42). The bytes are
// the ones that arrived, and the cap is the upload cap and not a second number.
func TestAnUploadedFileIsKeptByteForByte(t *testing.T) {
	w := newWorld(t)
	data := []byte("# One\n\nThe first chapter, at enough length to be read aloud.\n\n# Two\n\nThe second, likewise.\n")

	rec := w.post(t, "/api/v1/documents?name=book.md", data, "application/octet-stream")
	wantStatus(t, rec, http.StatusCreated)
	id := decodeBody[documentJSON](t, rec).ID

	got, err := w.store.Source(t.Context(), id)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("Source = %q, %v; want the upload exactly", got, err)
	}
	if store.MaxSourceBytes != ingest.MaxUpload {
		t.Errorf("a source may be %d bytes and an upload %d: the cap is one number", store.MaxSourceBytes, ingest.MaxUpload)
	}
}

func TestAPasteKeepsNoSourceAndALinkKeepsWhatWasFetched(t *testing.T) {
	w := newWorld(t)
	body, _ := json.Marshal(map[string]string{"title": "Willows", "text": sampleText})
	rec := w.do(t, http.MethodPost, "/api/v1/documents", string(body))
	wantStatus(t, rec, http.StatusCreated)
	if _, err := w.store.Source(t.Context(), decodeBody[documentJSON](t, rec).ID); !errors.Is(err, store.ErrNoSource) {
		t.Errorf("a paste's source = %v, want none", err)
	}

	page := `<html><head><meta property="og:title" content="Linked"></head><body><article><p>Kept as it came, ` +
		`so a changed page cannot change what she saved.</p></article></body></html>`
	w.api.Fetch = fakePage{contentType: "text/html; charset=utf-8", body: page}
	rec = w.do(t, http.MethodPost, "/api/v1/documents", `{"url": "https://example.com/piece"}`)
	wantStatus(t, rec, http.StatusCreated)
	got, err := w.store.Source(t.Context(), decodeBody[documentJSON](t, rec).ID)
	if err != nil || string(got) != page {
		t.Fatalf("a link's source = %q, %v; want the page that was fetched", got, err)
	}
	if strings.Contains(string(got), "https://example.com/piece") {
		t.Error("the address was kept as if it were the source")
	}
}

func TestDeletingADocumentOverTheAPIDeletesItsSource(t *testing.T) {
	w := newWorld(t)
	rec := w.post(t, "/api/v1/documents?name=notes.txt", []byte(sampleText), "application/octet-stream")
	wantStatus(t, rec, http.StatusCreated)
	id := decodeBody[documentJSON](t, rec).ID
	path := filepath.Join(w.dir, store.SourcesDir, id)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the source was not kept: %v", err)
	}

	wantStatus(t, w.do(t, http.MethodDelete, "/api/v1/documents/"+id+"?confirm=1", ""), http.StatusNoContent)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after the delete the source is %v, want gone", err)
	}
}
