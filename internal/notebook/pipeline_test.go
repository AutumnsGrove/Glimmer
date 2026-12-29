package notebook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestWriteDirHappyAndDeterministic(t *testing.T) {
	notes := Notes([]Document{sampleDoc()})
	now := at(2026, 12, 29)
	dir := filepath.Join(t.TempDir(), "glimmer-export")

	manifest, err := WriteDir(dir, notes, "r140.abc1234", now)
	if err != nil {
		t.Fatalf("WriteDir: %v", err)
	}
	if manifest.App != App || manifest.AppVersion != "r140.abc1234" || manifest.ExportVersion != ExportVersion {
		t.Errorf("manifest header = %+v", manifest)
	}
	if manifest.ExportedAt != "2026-12-29T18:00:00Z" {
		t.Errorf("exported_at = %q", manifest.ExportedAt)
	}
	// the file exists at its vault path and its manifest entry matches its bytes and sha256
	got, err := os.ReadFile(filepath.Join(dir, "Literature", "Glimmer", "the-hobbit.md"))
	if err != nil {
		t.Fatalf("read exported note: %v", err)
	}
	if string(got) != string(notes[0].Bytes) {
		t.Errorf("exported bytes differ from the note")
	}
	if len(manifest.Files) != 1 {
		t.Fatalf("manifest files = %+v", manifest.Files)
	}
	sum := sha256.Sum256(got)
	entry := manifest.Files[0]
	if entry.Path != notes[0].Path || entry.Bytes != len(got) || entry.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("manifest entry = %+v, want path, %d bytes and its sha256", entry, len(got))
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var decoded Manifest
	if decErr := json.Unmarshal(onDisk, &decoded); decErr != nil {
		t.Fatalf("manifest is not JSON: %v", decErr)
	}
	if len(decoded.Files) != 1 || decoded.Files[0].SHA256 != entry.SHA256 {
		t.Errorf("manifest on disk = %+v", decoded)
	}

	// a second export of the same library at the same time is byte-identical
	dir2 := filepath.Join(t.TempDir(), "glimmer-export")
	if _, err = WriteDir(dir2, notes, "r140.abc1234", now); err != nil {
		t.Fatalf("second WriteDir: %v", err)
	}
	for _, rel := range []string{"manifest.json", filepath.Join("Literature", "Glimmer", "the-hobbit.md")} {
		a, _ := os.ReadFile(filepath.Join(dir, rel))
		b, _ := os.ReadFile(filepath.Join(dir2, rel))
		if string(a) != string(b) {
			t.Errorf("%s differs between two identical exports", rel)
		}
	}
}

func TestWriteDirAcceptsAnExistingEmptyDirectory(t *testing.T) {
	dir := t.TempDir() // exists and is empty
	if _, err := WriteDir(dir, Notes([]Document{sampleDoc()}), "r1", at(2026, 12, 29)); err != nil {
		t.Fatalf("WriteDir into empty dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		t.Errorf("manifest missing: %v", err)
	}
}

func TestWriteDirBad(t *testing.T) {
	notes := Notes([]Document{sampleDoc()})
	now := at(2026, 12, 29)

	// non-empty destination: refused, and its content is untouched
	nonEmpty := t.TempDir()
	if err := os.WriteFile(filepath.Join(nonEmpty, "keep.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteDir(nonEmpty, notes, "r1", now); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("non-empty dir error = %v", err)
	}
	if kept, _ := os.ReadFile(filepath.Join(nonEmpty, "keep.txt")); string(kept) != "mine" {
		t.Errorf("a refused export changed the directory")
	}

	// a file where the directory should be
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteDir(file, notes, "r1", now); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file destination error = %v", err)
	}

	// a path that escapes the export directory: refused, and no staging directory is left behind
	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	bad := []Note{{Path: "../escape.md", Bytes: []byte("x")}}
	if _, err := WriteDir(dest, bad, "r1", now); err == nil {
		t.Fatal("an escaping note path was accepted")
	}
	entries, _ := os.ReadDir(parent)
	if len(entries) != 0 {
		t.Errorf("a failed export left files behind: %v", entries)
	}
}

func ingestServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body map[string]any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ingest" {
			t.Errorf("path = %q, want /api/ingest", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("request body is not JSON: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		handler(w, r, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPushHappy(t *testing.T) {
	docs := []Document{sampleDoc()}
	other := sampleDoc()
	other.ID = "ffff0000aaaa1111"
	other.Title = "Another"
	other.CreatedAt = at(2026, 12, 1)
	notes := Notes(append(docs, other))

	var mu sync.Mutex
	var seen []map[string]any
	results := []string{"created", "unchanged"}
	srv := ingestServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		mu.Lock()
		seen = append(seen, body)
		n := len(seen) - 1
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"path": body["path"], "hash": strings.Repeat("a", 64), "size": 1, "result": results[n],
		})
	})
	got, err := Push(t.Context(), srv.Client(), srv.URL, "test-token", notes)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(got) != 2 || got[0].Failed || got[1].Failed {
		t.Fatalf("results = %+v", got)
	}
	if got[0].Result != "created" || got[1].Result != "unchanged" {
		t.Errorf("results = %+v", got)
	}
	if len(seen) != 2 {
		t.Fatalf("requests = %d, want 2", len(seen))
	}
	// the payload carries the composed note: its path, title, body and metadata
	if seen[0]["path"] != notes[0].Path || seen[0]["title"] != notes[0].Title || seen[0]["body"] != notes[0].Body {
		t.Errorf("payload = %+v", seen[0])
	}
	meta, ok := seen[0]["metadata"].(map[string]any)
	if !ok || meta["source_app"] != "glimmer" || meta["source_id"] != "0123456789abcdef" {
		t.Errorf("payload metadata = %+v", seen[0]["metadata"])
	}
}

func TestPushConflictAndErrorsContinue(t *testing.T) {
	notes := Notes([]Document{sampleDoc(), func() Document {
		d := sampleDoc()
		d.ID = "second2222222222"
		d.Title = "Second"
		d.CreatedAt = at(2026, 12, 2)
		return d
	}()})
	requests := 0
	srv := ingestServer(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		requests++
		if requests == 1 {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"conflict","message":"section_changed"}}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		// a body with words in it must never be echoed into the result message
		_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"a private note sentence"}}`))
	})
	got, err := Push(t.Context(), srv.Client(), srv.URL, "tok", notes)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(got) != 2 || !got[0].Failed || !got[1].Failed {
		t.Fatalf("results = %+v", got)
	}
	if got[0].Message != "conflict: section_changed" {
		t.Errorf("conflict message = %q", got[0].Message)
	}
	if got[1].Message != "status 500: internal" {
		t.Errorf("server error message = %q", got[1].Message)
	}
	if strings.Contains(got[1].Message, "private note") {
		t.Errorf("the message echoed the response body: %q", got[1].Message)
	}
	if requests != 2 {
		t.Errorf("requests = %d, want both items attempted", requests)
	}
}

func TestPushUnauthorizedStopsEarly(t *testing.T) {
	notes := Notes([]Document{sampleDoc(), func() Document {
		d := sampleDoc()
		d.ID = "second2222222222"
		d.Title = "Second"
		d.CreatedAt = at(2026, 12, 2)
		return d
	}()})
	requests := 0
	srv := ingestServer(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		requests++
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"unauthorized"}}`))
	})
	got, err := Push(t.Context(), srv.Client(), srv.URL, "tok", notes)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(got) != 2 || !got[0].Failed || !got[1].Failed {
		t.Fatalf("results = %+v", got)
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1: a refused token must not be hammered", requests)
	}
	if !strings.Contains(got[1].Message, "unauthorized") {
		t.Errorf("remaining item message = %q", got[1].Message)
	}
}

func TestPushBad(t *testing.T) {
	notes := Notes([]Document{sampleDoc()})
	// no token: the error names the variable, never a value
	if _, err := Push(t.Context(), nil, "http://example.test", "  ", notes); err == nil || !strings.Contains(err.Error(), "GLIMMER_INGEST_TOKEN") {
		t.Errorf("missing token error = %v", err)
	}
	// a URL that is not http(s)
	if _, err := Push(t.Context(), nil, "ftp://example.test", "tok", notes); err == nil {
		t.Errorf("ftp URL accepted")
	}
	// a transport failure is a failed item, not a crash, and carries no token
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	got, err := Push(t.Context(), srv.Client(), url, "secret-token-value", notes)
	if err != nil {
		t.Fatalf("Push on a closed server: %v", err)
	}
	if len(got) != 1 || !got[0].Failed || strings.Contains(got[0].Message, "secret-token-value") {
		t.Errorf("result = %+v", got[0])
	}
}

func TestPushServerReturnsUnexpectedShape(t *testing.T) {
	notes := Notes([]Document{sampleDoc()})
	srv := ingestServer(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		_, _ = w.Write([]byte(`{"nonsense":true}`))
	})
	got, err := Push(t.Context(), srv.Client(), srv.URL, "tok", notes)
	if err != nil {
		t.Fatalf("Push: %v", err)
	}
	if len(got) != 1 || !got[0].Failed {
		t.Errorf("result = %+v", got[0])
	}
}

func TestPushEndpoint(t *testing.T) {
	tests := []struct{ base, want string }{
		{"", "http://127.0.0.1:8902/api/ingest"},
		{"http://host:8902", "http://host:8902/api/ingest"},
		{"http://host:8902/", "http://host:8902/api/ingest"},
		{"http://host:8902/api/ingest", "http://host:8902/api/ingest"},
		{"https://host.example/api/ingest/", "https://host.example/api/ingest"},
		{"http://host:8902/base", "http://host:8902/base/api/ingest"},
	}
	for _, tc := range tests {
		got, err := ingestEndpoint(tc.base)
		if err != nil || got != tc.want {
			t.Errorf("ingestEndpoint(%q) = %q, %v; want %q", tc.base, got, err, tc.want)
		}
	}
	for _, bad := range []string{"not a url", "ftp://host", "http://user:pw@host", "http:///nohost"} {
		if _, err := ingestEndpoint(bad); err == nil {
			t.Errorf("ingestEndpoint(%q) accepted", bad)
		}
	}
}
