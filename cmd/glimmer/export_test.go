package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/notebook"
	"github.com/AutumnsGrove/glimmer/internal/store"
)

// seedLibrary writes one document with a chapter and one highlight into a fresh store under dir and returns
// the data directory. Synthetic words only.
func seedLibrary(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "data")
	db, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	text := "Synthetic one. Synthetic two."
	nd := store.NewDocument{
		Document: store.Document{
			ID: "0123456789abcdef", Title: "Synthetic Book", Author: "A Test", SourceKind: "epub",
			SourceRef: "https://example.test/book.epub", Text: text, TextHash: "hash-" + text,
			WordCount: len(strings.Fields(text)),
		},
		Chapters: []store.Chapter{{ID: "c0", Idx: 0, Title: "One", Level: 1, Start: 0, End: 15}},
		Chunks:   []store.Chunk{{ID: "k0", Idx: 0, ChapterIdx: 0, Start: 0, End: 15, Text: "Synthetic one."}},
	}
	added := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if _, _, addErr := db.AddDocument(ctx, nd, added); addErr != nil {
		t.Fatal(addErr)
	}
	if _, err := db.AddAnnotation(ctx, store.Annotation{
		ID: "ann0000000000001", DocID: nd.ID, Start: 0, End: 5, Quote: "Synth", Note: "A synthetic note.", Color: "sky",
	}, added.Add(time.Hour), 5000); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExportWritesFilesHappy(t *testing.T) {
	dir := seedLibrary(t)
	out := filepath.Join(t.TempDir(), "export")
	var stdout, stderr bytes.Buffer
	if err := run([]string{"export", "-data", dir, "-out", out}, &stdout, &stderr); err != nil {
		t.Fatalf("run(export -out): %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "wrote 1 note(s) and manifest.json") {
		t.Errorf("stdout = %q", stdout.String())
	}
	note, err := os.ReadFile(filepath.Join(out, "Literature", "Glimmer", "synthetic-book.md"))
	if err != nil {
		t.Fatalf("exported note: %v", err)
	}
	for _, want := range []string{
		`title: "Synthetic Book"`, `source_app: "glimmer"`, `source_id: "0123456789abcdef"`,
		`kind: "epub"`, "<!-- app:glimmer section=highlights -->", "> Synth\n<!-- hl id=ann0000000000001 color=sky -->",
		"A synthetic note.",
	} {
		if !strings.Contains(string(note), want) {
			t.Errorf("exported note is missing %q:\n%s", want, note)
		}
	}
	var manifest notebook.Manifest
	raw, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil || len(manifest.Files) != 1 {
		t.Errorf("manifest = %+v, %v", manifest, err)
	}
	if manifest.Files[0].Path != "Literature/Glimmer/synthetic-book.md" || manifest.Files[0].SHA256 == "" {
		t.Errorf("manifest entry = %+v", manifest.Files[0])
	}
}

func TestExportPushHappyAndConflict(t *testing.T) {
	dir := seedLibrary(t)
	t.Setenv(exportIngestTokenVar, "synthetic-token")
	requests := 0
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		gotPath, _ = body["path"].(string)
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "created", "path": gotPath})
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	if err := run([]string{"export", "-data", dir, "-push", "-ingest", srv.URL}, &stdout, &stderr); err != nil {
		t.Fatalf("run(export -push): %v\n%s", err, stderr.String())
	}
	if requests != 1 || gotAuth != "Bearer synthetic-token" || gotPath != "Literature/Glimmer/synthetic-book.md" {
		t.Errorf("requests = %d, auth = %q, path = %q", requests, gotAuth, gotPath)
	}
	if !strings.Contains(stdout.String(), "created   Literature/Glimmer/synthetic-book.md") {
		t.Errorf("stdout = %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "synthetic-token") {
		t.Errorf("the token reached the output: %q", stdout.String())
	}

	// a 409 conflict is reported per item and fails the run, leaving the note untouched on the notebook side
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":"conflict","message":"section_changed"}}`))
	})
	stdout.Reset()
	err := run([]string{"export", "-data", dir, "-push", "-ingest", srv.URL}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "1 note(s) failed") {
		t.Fatalf("conflict run error = %v", err)
	}
	if !strings.Contains(stdout.String(), "conflict: section_changed") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestExportBad(t *testing.T) {
	dir := seedLibrary(t)
	// neither -out nor -push: nothing to do is an error that names both flags
	var stdout, stderr bytes.Buffer
	if err := run([]string{"export", "-data", dir}, &stdout, &stderr); err == nil || !strings.Contains(err.Error(), "-out") || !strings.Contains(err.Error(), "-push") {
		t.Errorf("no-op export error = %v", err)
	}
	// -push with no token names the variable only
	t.Setenv(exportIngestTokenVar, "")
	if err := run([]string{"export", "-data", dir, "-push", "-ingest", "http://127.0.0.1:1"}, &stdout, &stderr); err == nil || !strings.Contains(err.Error(), exportIngestTokenVar) {
		t.Errorf("missing token error = %v", err)
	}
	// -out into a non-empty directory is refused without touching it
	nonEmpty := t.TempDir()
	if err := os.WriteFile(filepath.Join(nonEmpty, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"export", "-data", dir, "-out", nonEmpty}, &stdout, &stderr); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("non-empty out error = %v", err)
	}
	// a data dir with no database yet is opened fresh and exports nothing, cleanly
	empty := filepath.Join(t.TempDir(), "fresh")
	outEmpty := filepath.Join(t.TempDir(), "out")
	if err := run([]string{"export", "-data", empty, "-out", outEmpty}, &stdout, &stderr); err != nil {
		t.Fatalf("empty library export: %v", err)
	}
	if !strings.Contains(stdout.String(), "wrote 0 note(s)") {
		t.Errorf("empty library stdout = %q", stdout.String())
	}
}

func TestExportParsesFlags(t *testing.T) {
	inv, err := parseInvocation([]string{"export", "-out", "some-dir", "-push", "-ingest", "http://example.test"}, io.Discard)
	if err != nil {
		t.Fatalf("parseInvocation(export): %v", err)
	}
	if inv.command != "export" || inv.exportOut != "some-dir" || !inv.exportPush || inv.exportIngest != "http://example.test" {
		t.Errorf("invocation = %+v", inv)
	}
	if inv.snapshotOut != "" {
		t.Errorf("export took snapshot's -out: %+v", inv)
	}
	// snapshot still defaults to its own file
	snap, err := parseInvocation([]string{"snapshot"}, io.Discard)
	if err != nil || snap.snapshotOut != store.SnapshotName {
		t.Errorf("snapshot invocation = %+v, %v", snap, err)
	}
}
