// Package store is the only place that talks to SQLite: it opens the database, applies the migrations and
// takes the snapshot the update watcher asks for. It writes no sockets, holds no server and knows nothing
// about HTTP, so a test opens a temporary database and reads real rows.
//
// The file is SQLite with WAL and two handles on it, because one writer and one connection are not the same
// rule (homelab docs/project-start.md §2.4). The writer is a single connection: one writer is the invariant
// (AGENTS.md, "Traps already paid for"), because a second concurrent writer under WAL is how "database is
// locked" becomes a support ticket. Reads go to a separate handle with a small pool and PRAGMA query_only,
// so a slow read cannot stop the writer, the narration workers or the next request behind it. On 2026-12-13
// a 47.7 s library page did exactly that while /healthz stayed green, which read as a broken release.
//
// A method says which handle it uses: s.db writes, s.readDB() reads. Nothing picks one by accident.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // cgo-free SQLite: CGO_ENABLED=0 is an invariant (AGENTS.md)
)

// readPoolSize is how many read connections the pool holds. The box is a potato with four cores and one
// reader of its own: four is enough to keep a slow read from blocking the rest and small enough that the
// page cache stays honest. It is a ceiling, not a reservation: idle connections are closed.
const readPoolSize = 4

// readTimeout bounds every read that arrives without a deadline of its own. A read holding a connection
// forever is how one query becomes an outage, so the store refuses to be the place that waits. It is well
// above any single query this app makes (the 47.7 s join of 2026-12-13 is gone with its index, #75) and well
// below a request anyone would sit through.
const readTimeout = 10 * time.Second

// checkTimeout is doctor's bound on PRAGMA quick_check, which is not a read like the others: it walks the whole
// file, so a library of any size takes its time and a healthy one must not be called damaged because it hit a
// request's ceiling. Long enough to finish a real database, short enough that a wedged doctor still says so.
const checkTimeout = 5 * time.Minute

// Name is the database file inside the data directory. The update watcher names the same file when it
// decides whether there is anything to snapshot, so this and deploy/watcher/update.sh move together.
const Name = "glimmer.db"

// SnapshotName is the pre-update snapshot inside the data directory. deploy/watcher/update.sh names the same
// path when it decides whether a snapshot this run wrote is there to restore.
const SnapshotName = "backups/pre-update.db"

// DirMode and FileMode keep the library private: text is the irreplaceable part, and the box is shared with
// other services whose users have no business reading it.
const (
	DirMode  fs.FileMode = 0o700
	FileMode fs.FileMode = 0o600
)

// migrations is the append-only sequence, ordered by file name. The number in the name is the position;
// PRAGMA user_version is how many have been applied.
//
//go:embed migrations/*.sql
var migrations embed.FS

// Store is an open database. Close it when the process ends; nothing here holds a background goroutine.
type Store struct {
	db  *sql.DB // the writer: exactly one connection, every statement serialised (AGENTS.md)
	rdb *sql.DB // the reader pool: same file, query_only, several connections

	path string
}

// readDB is the handle a read uses. OpenReadOnly and the snapshot's own transactions have no second handle,
// so they fall back to whatever they opened.
func (s *Store) readDB() *sql.DB {
	if s.rdb != nil {
		return s.rdb
	}
	return s.db
}

// readCtx gives a read a deadline if the caller did not. It is applied by the read methods rather than by a
// request middleware, because the audio handlers stream for minutes and a whole-request timeout would cut
// them off; what needs a bound is a query holding a connection, not the response being written.
func readCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, readTimeout)
}

// Open creates or opens the database in dir, applies any migrations this build has not run yet, and returns
// it ready to use. dir is created if it does not exist.
func Open(ctx context.Context, dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("no data directory: set GLIMMER_DATA_DIR")
	}
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return nil, fmt.Errorf("create data directory %s: %w", dir, err)
	}
	path := filepath.Join(dir, Name)

	// The pragmas are per connection and modernc applies them on open. journal_mode is persistent, but
	// stating it here means a database file that arrived without WAL (restored, copied) is fixed on open.
	// _txlock=immediate takes the write lock when a transaction opens rather than at its first write, which
	// is what the house standard means by one serialised writer (§2.4); with one connection it changes
	// nothing today and it is the right shape the day the pool is a number other than one.
	dsn := "file:" + path +
		"?_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_txlock=immediate"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One connection: one writer, and no second connection to surprise it (AGENTS.md).
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	s := &Store{db: db, path: path}
	if err = s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	// sqlite creates the file with the process umask, which on the box is whatever the shell had. The
	// library is private, so the mode is set rather than inherited.
	if err = os.Chmod(path, FileMode); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set mode on %s: %w", path, err)
	}

	// The reader pool opens after the migrations, so it never sees a half-applied schema. query_only is a
	// guard rail, not an optimisation: a write that reaches this handle fails loudly instead of quietly
	// becoming a second writer.
	rdb, err := sql.Open("sqlite", "file:"+path+
		"?_pragma=busy_timeout(5000)"+
		"&_pragma=query_only(1)"+
		"&_pragma=foreign_keys(1)"+
		"&_pragma=synchronous(NORMAL)")
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s for reading: %w", path, err)
	}
	rdb.SetMaxOpenConns(readPoolSize)
	rdb.SetMaxIdleConns(readPoolSize)
	rdb.SetConnMaxLifetime(0)
	if err := rdb.PingContext(ctx); err != nil {
		_ = rdb.Close()
		_ = db.Close()
		return nil, fmt.Errorf("open %s for reading: %w", path, err)
	}
	s.rdb = rdb
	return s, nil
}

// Path is the database file. doctor reports it; nothing else should need it.
func (s *Store) Path() string { return s.path }

// OpenReadOnly opens an existing database without creating, migrating or changing permissions, so doctor can
// look at an installation without being a thing that changes it. A missing file is an error: there is
// nothing to read.
func OpenReadOnly(ctx context.Context, dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("no data directory: set GLIMMER_DATA_DIR")
	}
	path := filepath.Join(dir, Name)
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open %s read-only: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s read-only: %w", path, err)
	}
	return &Store{db: db, path: path}, nil
}

// Close releases both handles. It is safe to call once.
func (s *Store) Close() error {
	if s.rdb != nil {
		if err := s.rdb.Close(); err != nil {
			_ = s.db.Close()
			return fmt.Errorf("close the reader pool: %w", err)
		}
	}
	return s.db.Close()
}

// migrate applies every migration after the recorded version, each in its own transaction together with the
// version bump, so a failed migration leaves the previous version intact rather than half a schema.
func (s *Store) migrate(ctx context.Context) error {
	names, err := migrationNames()
	if err != nil {
		return err
	}

	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > len(names) {
		return fmt.Errorf("database schema is version %d but this build knows %d: it was written by a newer "+
			"Glimmer, and running it would be a downgrade", version, len(names))
	}
	if version == len(names) {
		return nil
	}

	for i := version; i < len(names); i++ {
		body, err := migrations.ReadFile("migrations/" + names[i])
		if err != nil {
			return fmt.Errorf("read migration %s: %w", names[i], err)
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", names[i], err)
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", names[i], err)
		}
		// PRAGMA cannot take a bound parameter, and the value is this loop's index.
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(i+1)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", names[i], err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", names[i], err)
		}
	}
	return nil
}

func migrationNames() ([]string, error) {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names, nil
}

// SchemaVersion is how many migrations have been applied, and how many this build knows about.
func (s *Store) SchemaVersion(ctx context.Context) (applied, known int, err error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	names, err := migrationNames()
	if err != nil {
		return 0, 0, err
	}
	if err := s.readDB().QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
		return 0, 0, fmt.Errorf("read schema version: %w", err)
	}
	return applied, len(names), nil
}

// JournalMode reports the journal mode SQLite actually chose, which is not always the one asked for: a
// filesystem that cannot do WAL silently falls back, and that fallback is a performance and concurrency
// property worth seeing. doctor asks rather than assuming.
func (s *Store) JournalMode(ctx context.Context) (string, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	var mode string
	if err := s.readDB().QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		return "", fmt.Errorf("read journal mode: %w", err)
	}
	return mode, nil
}

// QuickCheck is SQLite's own structural check. It is the one thing that knows whether the file is a database
// at all, so doctor runs it rather than trusting that opening succeeded. It reads from the pool, because a
// check is the last thing that should hold the writer, and it gets checkTimeout rather than a read's ceiling:
// it is slow on a large library by nature, and a slow healthy one must not be reported as damaged.
func (s *Store) QuickCheck(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	var result string
	if err := s.readDB().QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return fmt.Errorf("quick_check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("quick_check reported %q", result)
	}
	return nil
}

// Snapshot copies the database to path, consistently, while the database stays open and serving. It runs on
// the writer, and that is deliberate: VACUUM INTO is the one operation that must see a consistent whole
// database, so it is the one read that may hold the writer (#76, "Not in scope").
//
// It writes a temporary file and renames it into place, because VACUUM INTO refuses an existing target and
// a rename is atomic: the update watcher's rule is that a snapshot file exists only when this run wrote it,
// so a half-written one would be worse than none. The returned size is what was written, which the caller
// prints: a backup whose size nobody looked at is a backup nobody checked.
func (s *Store) Snapshot(ctx context.Context, path string) (int64, error) {
	if path == "" {
		return 0, errors.New("no snapshot path")
	}
	if err := os.MkdirAll(filepath.Dir(path), DirMode); err != nil {
		return 0, fmt.Errorf("create snapshot directory: %w", err)
	}
	tmp := path + ".tmp"
	// A leftover temporary file from a killed run would also be refused by VACUUM INTO.
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("remove stale %s: %w", tmp, err)
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		return 0, fmt.Errorf("snapshot to %s: %w", tmp, err)
	}
	if err := os.Chmod(tmp, FileMode); err != nil {
		return 0, fmt.Errorf("set mode on %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return 0, fmt.Errorf("move snapshot into %s: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("stat snapshot %s: %w", path, err)
	}
	return info.Size(), nil
}
