package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The store's own connection is where the pragmas live, so this is the only place the foreign-key and STRICT
// behaviour can be asserted against the connection the app actually uses.
func TestConstraintsAreEnforced(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)

	// STRICT: a text value in an integer column is a failed write, not a coerced zero.
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO docs (id, source_kind, text, text_hash, word_count, created_at)
		 VALUES ('d1', 'paste', 'hello', 'h1', 'twelve', '2026-12-09T00:00:00Z')`); err == nil {
		t.Error("STRICT accepted text in word_count")
	}

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO docs (id, source_kind, text, text_hash, word_count, created_at)
		 VALUES ('d1', 'paste', 'hello', 'h1', 1, '2026-12-09T00:00:00Z')`); err != nil {
		t.Fatalf("insert document: %v", err)
	}

	// The foreign key is on: a chapter pointing at a document that does not exist is refused.
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO chapters (id, doc_id, idx, start_off, end_off)
		 VALUES ('c1', 'nope', 0, 0, 5)`); err == nil {
		t.Error("foreign key accepted a chapter for a missing document")
	}
}

func TestSnapshotCopiesCommittedRows(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO docs (id, source_kind, text, text_hash, word_count, created_at)
		 VALUES ('d1', 'paste', 'hello', 'h1', 1, '2026-12-09T00:00:00Z')`); err != nil {
		t.Fatalf("insert document: %v", err)
	}

	path := filepath.Join(t.TempDir(), "backups", "pre-update.db")
	size, err := s.Snapshot(ctx, path)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if size <= 0 {
		t.Errorf("Snapshot reported %d bytes", size)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}
	if info.Size() != size {
		t.Errorf("reported %d bytes, file is %d", size, info.Size())
	}
	if got := info.Mode().Perm(); got != FileMode {
		t.Errorf("snapshot mode = %o, want %o", got, FileMode)
	}
	if _, statErr := os.Stat(path + ".tmp"); !os.IsNotExist(statErr) {
		t.Errorf("temporary file %s.tmp was left behind", path)
	}

	// The copy is a working database, at the same schema version, with the row that was committed to the
	// original. WAL is the reason this is a real test: the row had not been checkpointed into the file.
	copied, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer func() { _ = copied.Close() }()
	var applied int
	if err := copied.QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
		t.Fatalf("snapshot schema version: %v", err)
	}
	if applied == 0 {
		t.Error("snapshot has no schema applied")
	}
	var text string
	if err := copied.QueryRowContext(ctx, `SELECT text FROM docs WHERE id = 'd1'`).Scan(&text); err != nil {
		t.Fatalf("read copied row: %v", err)
	}
	if text != "hello" {
		t.Errorf("copied text = %q, want hello", text)
	}
}

// TestSnapshotReplacesAnExistingFile covers the second run of an update: the watcher deletes the old snapshot,
// but a hand-run snapshot should not fail because yesterday's file is still there.
func TestSnapshotReplacesAnExistingFile(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)
	path := filepath.Join(t.TempDir(), "pre-update.db")
	if err := os.WriteFile(path, []byte("not a database"), FileMode); err != nil {
		t.Fatalf("seed stale snapshot: %v", err)
	}
	if _, err := s.Snapshot(ctx, path); err != nil {
		t.Fatalf("Snapshot over a stale file: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() < 4096 {
		t.Errorf("snapshot is %d bytes, which is not a database", info.Size())
	}
}

func TestSnapshotRequiresAPath(t *testing.T) {
	s := openInternal(t)
	if _, err := s.Snapshot(context.Background(), ""); err == nil {
		t.Fatal("Snapshot accepted an empty path")
	}
}

func TestQuickCheckAndJournalMode(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)
	if err := s.QuickCheck(ctx); err != nil {
		t.Errorf("QuickCheck on a fresh database: %v", err)
	}
	mode, err := s.JournalMode(ctx)
	if err != nil {
		t.Fatalf("JournalMode: %v", err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Errorf("journal mode = %q, want wal", mode)
	}
}

func openInternal(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// A database on the box ran 0001 long ago and holds documents. Opening it with a build that has 0002 has to
// add the columns and lose nothing, which is the only way to learn that a migration is safe short of running
// it on the box.
func TestAVersionOneDatabaseUpgradesAndKeepsItsRows(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "data")

	// Make the database as the previous release left it: only 0001 applied, one document, one job.
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) < 2 {
		t.Skip("there is no second migration to upgrade to")
	}
	if err = os.MkdirAll(dir, DirMode); err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open("sqlite", "file:"+filepath.Join(dir, Name)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	first, err := migrations.ReadFile("migrations/" + names[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		string(first),
		`INSERT INTO docs (id, source_kind, text, text_hash, word_count, created_at) VALUES ('d1', 'paste', 'Hi.', 'h', 1, '2026-12-09T00:00:00.000Z')`,
		`INSERT INTO jobs (id, doc_id, state) VALUES ('j1', 'd1', 'queued')`,
		`PRAGMA user_version = 1`,
	} {
		if _, err = old.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("build the old database: %v", err)
		}
	}
	_ = old.Close()

	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatalf("open the old database: %v", err)
	}
	defer func() { _ = s.Close() }()

	if applied, known, _ := s.SchemaVersion(ctx); applied != known {
		t.Errorf("schema version %d of %d after the upgrade", applied, known)
	}
	doc, err := s.Document(ctx, "d1")
	if err != nil || doc.Text != "Hi." {
		t.Errorf("document after the upgrade = %+v, %v", doc, err)
	}
	job, err := s.Job(ctx, "j1")
	if err != nil || job.State != JobQueued || job.SpecJSON != "" || job.Total != 0 {
		t.Errorf("job after the upgrade = %+v, %v; want the old row with the new columns defaulted", job, err)
	}
}

// TestTheLibraryListJoinIsIndexed is the regression test for migration 0008. The list finds a chunk's
// recording by joining `segments` on (text, spec_json); without an index on that text SQLite scans every
// segment once per chunk, which took 47.7 s for one page on the box's own library and, on the single
// connection the store keeps, stopped the whole app for the duration. A timing test would be a coin toss on
// a busy laptop, so this pins the plan instead: the join must search an index, never scan.
func TestTheLibraryListJoinIsIndexed(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)

	const documents, chunks = 1, 400
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO docs (id, source_kind, text, text_hash, word_count, created_at)
		 VALUES ('d1', 'paste', 'hello', 'h1', 1, '2026-12-09T00:00:00Z')`); err != nil {
		t.Fatalf("insert document: %v", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO chapters (id, doc_id, idx, start_off, end_off) VALUES ('c1', 'd1', 0, 0, 5)`); err != nil {
		t.Fatalf("insert chapter: %v", err)
	}
	for i := range chunks {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO segments (id, text, text_hash, spec_json, created_at)
			 VALUES (?, ?, ?, '{"voice":"v"}', '2026-12-09T00:00:00Z')`,
			"g"+strconv.Itoa(i), "segment "+strconv.Itoa(i), "h"+strconv.Itoa(i)); err != nil {
			t.Fatalf("insert segment: %v", err)
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO chunks (id, doc_id, chapter_id, idx, start_off, end_off, text)
			 VALUES (?, 'd1', 'c1', ?, 0, 5, ?)`,
			"k"+strconv.Itoa(i), i, "segment "+strconv.Itoa(i)); err != nil {
			t.Fatalf("insert chunk: %v", err)
		}
	}
	// Without statistics the planner has no opinion and will happily scan a small table.
	if _, err := s.db.ExecContext(ctx, "ANALYZE"); err != nil {
		t.Fatalf("ANALYZE: %v", err)
	}

	rows, err := s.db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+readingsSQL(documents), "m", "v", `{"voice":"v"}`, "d1")
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer func() { _ = rows.Close() }()

	indexed := false
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatalf("scan the plan: %v", err)
		}
		if strings.Contains(detail, "SCAN g") {
			t.Errorf("the library list scans segments: %q; migration 0008 indexes segments (text, spec_json)", detail)
		}
		if strings.Contains(detail, "USING INDEX segments_text_spec") {
			indexed = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the plan: %v", err)
	}
	if !indexed {
		t.Error("the library list does not search segments_text_spec; it is the index migration 0008 adds")
	}
}
