package store_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

// withSource is a document that was made from a file.
func withSource(name string, data []byte) store.NewDocument {
	nd := doc(name)
	nd.SourceKind = "epub"
	nd.Source = data
	return nd
}

func sourceFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, store.SourcesDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestADocumentAddedFromAFileKeepsItsBytesExactly(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	// Not text: an epub is a zip, and the bytes must survive untouched.
	data := []byte("PK\x03\x04 not really a zip \x00\xff\xfe line\r\nend")

	id, created, err := s.AddDocument(ctx, withSource("a", data), t0)
	if err != nil || !created {
		t.Fatalf("AddDocument = %q, %v, %v", id, created, err)
	}
	got, err := s.Source(ctx, id)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("Source = %q, %v; want the bytes back exactly", got, err)
	}
	stored, err := s.Document(ctx, id)
	if err != nil || stored.SourceRef != "sources/"+id {
		t.Errorf("source_ref = %q, %v; want sources/%s", stored.SourceRef, err, id)
	}

	// The library is private, like the database: a file in the data directory is hers alone.
	info, err := os.Stat(filepath.Join(dir, store.SourcesDir, id))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != store.FileMode {
		t.Errorf("source mode = %v, want %v", info.Mode().Perm(), store.FileMode)
	}
	if d, err := os.Stat(filepath.Join(dir, store.SourcesDir)); err != nil || d.Mode().Perm() != store.DirMode {
		t.Errorf("sources directory = %v, %v; want mode %v", d, err, store.DirMode)
	}
}

func TestAPasteHasNoSource(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	id, _, err := s.AddDocument(ctx, doc("pasted"), t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Source(ctx, id); !errors.Is(err, store.ErrNoSource) {
		t.Errorf("Source of a paste = %v, want ErrNoSource", err)
	}
	if d, err := s.Document(ctx, id); err != nil || d.SourceRef != "" {
		t.Errorf("source_ref = %q, %v; want empty", d.SourceRef, err)
	}
	if files := sourceFiles(t, dir); len(files) != 0 {
		t.Errorf("sources = %v, want none written for a paste", files)
	}
	// A document that does not exist is not "no source": the two answers differ.
	if _, err := s.Source(ctx, "d-nobody"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Source of nothing = %v, want ErrNotFound", err)
	}
}

func TestDeletingADocumentDeletesItsSourceAndOnlyIts(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("first")), t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDocument(ctx, withSource("b", []byte("second")), t0); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteDocument(ctx, "d-a"); err != nil {
		t.Fatal(err)
	}
	if files := sourceFiles(t, dir); len(files) != 1 || files[0] != "d-b" {
		t.Errorf("sources after the delete = %v, want only d-b's", files)
	}
	if got, err := s.Source(ctx, "d-b"); err != nil || string(got) != "second" {
		t.Errorf("the other document's source = %q, %v; want it untouched", got, err)
	}
	if err := s.DeleteDocument(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting again = %v, want ErrNotFound", err)
	}
}

func TestAFailedDeleteLeavesTheSourceWhereItWas(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("keep me")), t0); err != nil {
		t.Fatal(err)
	}
	// Nothing to delete is not a reason to touch a file: the id names no document.
	if err := s.DeleteDocument(ctx, "d-other"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete of a stranger = %v", err)
	}
	if files := sourceFiles(t, dir); len(files) != 1 {
		t.Errorf("sources = %v, want d-a's still there", files)
	}
}

func TestADocumentWhoseSourceWasRemovedByHandIsNotBroken(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	id, _, err := s.AddDocument(ctx, withSource("a", []byte("gone soon")), t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, store.SourcesDir, id)); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Source(ctx, id); !errors.Is(err, store.ErrNoSource) {
		t.Errorf("Source = %v, want ErrNoSource, not an error to report as damage", err)
	}
	if d, err := s.Document(ctx, id); err != nil || d.Text == "" {
		t.Errorf("the document = %v, %v; want it whole", d, err)
	}
	// And it can still be deleted: a missing file is not a reason to refuse.
	if err := s.DeleteDocument(ctx, id); err != nil {
		t.Errorf("delete with the file already gone = %v, want nil", err)
	}
}

func TestSavingTheSameTextAgainKeepsTheFirstSource(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("the first file")), t0); err != nil {
		t.Fatal(err)
	}
	// The same text again (the hash is the same), from other bytes: D11 stores nothing, and that includes this.
	again := withSource("a", []byte("a different file with the same text"))
	if _, created, err := s.AddDocument(ctx, again, t0); err != nil || created {
		t.Fatalf("AddDocument again = %v, %v; want created false", created, err)
	}
	if got, _ := s.Source(ctx, "d-a"); string(got) != "the first file" {
		t.Errorf("Source = %q, want the first file kept", got)
	}
}

func TestAnInsertThatFailsLeavesNoFileBehind(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	bad := withSource("a", []byte("never kept"))
	bad.Chunks[0].ChapterIdx = 9 // names a chapter that does not exist, so the insert fails after the file is written

	if _, _, err := s.AddDocument(ctx, bad, t0); err == nil {
		t.Fatal("AddDocument accepted a chunk in a chapter that does not exist")
	}
	if files := sourceFiles(t, dir); len(files) != 0 {
		t.Errorf("sources = %v, want the file removed with the failed insert", files)
	}
	if _, err := s.Document(ctx, "d-a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("document = %v, want none", err)
	}
}

func TestASourceOverTheCapIsRefusedAndNothingIsWritten(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	big := withSource("a", bytes.Repeat([]byte("x"), store.MaxSourceBytes+1))
	if _, _, err := s.AddDocument(ctx, big, t0); err == nil || !strings.Contains(err.Error(), "over the 25 MiB") {
		t.Fatalf("AddDocument = %v, want a refusal that names the cap", err)
	}
	if files := sourceFiles(t, dir); len(files) != 0 {
		t.Errorf("sources = %v, want none", files)
	}
}

func TestAnIDThatCouldEscapeTheDirectoryNamesNoFile(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	nd := withSource("a", []byte("x"))
	nd.ID = "../escape"
	if _, _, err := s.AddDocument(ctx, nd, t0); err == nil {
		t.Fatal("AddDocument kept a file for an id with a path in it")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); err == nil {
		t.Error("a file was written outside the sources directory")
	}
}

func TestAddingTheSameTextAfterADeleteKeepsTheNewSource(t *testing.T) {
	ctx := t.Context()
	s, dir := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("old")), t0); err != nil {
		t.Fatal(err)
	}
	// The re-add lands in the window between the delete's commit and its cleanup, which is where the old
	// order (commit, then remove sources/<id>) destroyed the new file.
	store.AfterDeleteCommit(func() {
		if _, _, err := s.AddDocument(ctx, withSource("a", []byte("new")), t0); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(func() { store.AfterDeleteCommit(nil) })
	if err := s.DeleteDocument(ctx, "d-a"); err != nil {
		t.Fatal(err)
	}
	if files := sourceFiles(t, dir); len(files) != 1 || files[0] != "d-a" {
		t.Fatalf("sources = %v, want only the re-added d-a, and no leftover aside file", files)
	}
	if got, err := s.Source(ctx, "d-a"); err != nil || string(got) != "new" {
		t.Errorf("source after delete and re-add = %q, %v; want the new bytes", got, err)
	}
}

func TestADeleteThatCannotMoveTheSourceIsNotADeletedDocument(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	if _, _, err := s.AddDocument(ctx, withSource("a", []byte("keep")), t0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.FailSourceRename(errors.New("read-only file system")))
	err := s.DeleteDocument(ctx, "d-a")
	if err == nil || errors.Is(err, store.ErrSourceLeft) {
		t.Fatalf("delete = %v, want a plain failure, not ErrSourceLeft", err)
	}
	if _, err := s.Document(ctx, "d-a"); err != nil {
		t.Errorf("the document must still be there after a failed delete: %v", err)
	}
}
