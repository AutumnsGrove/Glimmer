package store

import (
	"context"
	"testing"
	"time"
)

// The bug this file exists for: one connection for everything meant any statement in flight stopped every
// other one. On 2026-12-13 a 47.7 s library page held it and the whole app queued behind it, while /healthz
// stayed green (#76). The property to prove is not speed, it is that a read and a write are two handles.

// queueBudget is how long a statement may wait for its handle before the test calls it wedged. It is generous
// next to a temporary database: a queued statement on the old shape waits for the test itself, so it does not
// race, it hangs.
const queueBudget = 2 * time.Second

// seedOneDocument writes a document and a chapter directly, so the reads below have something to find.
func seedOneDocument(t *testing.T, ctx context.Context, s *Store) {
	t.Helper()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO docs (id, source_kind, text, text_hash, word_count, created_at)
		 VALUES ('d1', 'paste', 'hello', 'h1', 1, '2026-12-13T00:00:00Z')`); err != nil {
		t.Fatalf("insert document: %v", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO chapters (id, doc_id, idx, start_off, end_off)
		 VALUES ('c1', 'd1', 0, 0, 5)`); err != nil {
		t.Fatalf("insert chapter: %v", err)
	}
}

// TestAReadAnswersWhileTheWriterIsBusy holds the writer's connection in an open transaction, which is what a
// slow write looks like from the pool's point of view, and asks for a read while it is held. With one
// connection the read waits for the test to let go, so it never answers and the deadline below fails it.
func TestAReadAnswersWhileTheWriterIsBusy(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)
	seedOneDocument(t, ctx, s)

	held, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatalf("take the writer's connection: %v", err)
	}
	defer func() { _ = held.Close() }()
	if _, err := held.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("begin on the writer: %v", err)
	}
	defer func() { _, _ = held.ExecContext(ctx, "ROLLBACK") }()

	readCtx, cancel := context.WithTimeout(ctx, queueBudget)
	defer cancel()
	if _, err := s.Document(readCtx, "d1"); err != nil {
		t.Fatalf("a read waited for the writer and gave up after %s: %v", queueBudget, err)
	}
}

// TestAWriteAnswersWhileAReadIsOpen is the other half: a read transaction that is still open must not stop a
// write. Under WAL it does not, and holding one open is the shape that used to wedge the app when the read
// had the only connection.
func TestAWriteAnswersWhileAReadIsOpen(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)
	seedOneDocument(t, ctx, s)

	reader, err := s.readDB().Conn(ctx)
	if err != nil {
		t.Fatalf("take a reader's connection: %v", err)
	}
	defer func() { _ = reader.Close() }()
	if _, err := reader.ExecContext(ctx, "BEGIN"); err != nil {
		t.Fatalf("begin a read transaction: %v", err)
	}
	var n int
	if err := reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM chunks").Scan(&n); err != nil {
		t.Fatalf("open the read transaction: %v", err)
	}
	defer func() { _, _ = reader.ExecContext(ctx, "ROLLBACK") }()

	writeCtx, cancel := context.WithTimeout(ctx, queueBudget)
	defer cancel()
	if err := s.PutSetting(writeCtx, "theme", `{"ink":"#111"}`, time.Now()); err != nil {
		t.Fatalf("a write waited for an open read and gave up after %s: %v", queueBudget, err)
	}
}

// TestTheReaderPoolIsNotOneConnection is the cheap statement of the same thing: the read handle really is a
// pool, so a second read does not need the first to finish. If someone sets the pool back to one, this fails
// before the tests above have to explain why.
func TestTheReaderPoolIsNotOneConnection(t *testing.T) {
	s := openInternal(t)

	if s.readDB() == s.db {
		t.Fatal("reads share the writer's handle")
	}
	if got := s.readDB().Stats().MaxOpenConnections; got != readPoolSize {
		t.Errorf("read pool holds %d connections, want %d", got, readPoolSize)
	}
	if got := s.db.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("writer holds %d connections, want exactly 1", got)
	}
}

// TestTheReaderPoolCannotWrite is why the pool is opened with query_only: a write that reaches it must fail
// loudly rather than quietly become the second writer the trap list forbids (AGENTS.md).
func TestTheReaderPoolCannotWrite(t *testing.T) {
	ctx := context.Background()
	s := openInternal(t)
	seedOneDocument(t, ctx, s)

	_, err := s.readDB().ExecContext(ctx,
		`UPDATE docs SET title = 'clobbered' WHERE id = 'd1'`)
	if err == nil {
		t.Fatal("the reader pool accepted a write")
	}
	var title string
	if err := s.readDB().QueryRowContext(ctx, `SELECT COALESCE(title, '') FROM docs WHERE id = 'd1'`).Scan(&title); err != nil {
		t.Fatalf("read the title back: %v", err)
	}
	if title == "clobbered" {
		t.Error("the reader pool's write landed")
	}
}

// TestAReadWithoutADeadlineStillGetsOne records the second half of #76: the store refuses to be the place
// that waits. A read that arrives with no deadline of its own is bounded by readTimeout rather than by
// whatever the caller does next.
func TestAReadWithoutADeadlineStillGetsOne(t *testing.T) {
	given, cancel := readCtx(context.Background())
	defer cancel()
	if _, ok := given.Deadline(); !ok {
		t.Fatal("a read with no deadline of its own was given none")
	}

	// A caller that already has a deadline keeps its own, whatever it is.
	original := context.Background()
	mine, mineCancel := context.WithTimeout(original, time.Minute)
	defer mineCancel()
	kept, keptCancel := readCtx(mine)
	defer keptCancel()
	if deadline, _ := kept.Deadline(); !deadline.Equal(mustDeadline(t, mine)) {
		t.Errorf("readCtx replaced the caller's deadline with %s", deadline)
	}
}

func mustDeadline(t *testing.T, ctx context.Context) time.Time {
	t.Helper()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("the caller's context had no deadline")
	}
	return deadline
}

// TestCloseShutsBothHandles is the resource half: a read pool left open keeps the file busy, and the doctor
// and the watcher both open the database and expect to be able to close it.
func TestCloseShutsBothHandles(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rdb := s.readDB()
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := rdb.PingContext(ctx); err == nil {
		t.Error("the read pool answered after Close")
	}
}
