package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// SourcesDir is where the bytes of an upload live, under the data directory: one file per document, named by
// its id. It is the one place in the data directory that is not a cache. The audio can be rebuilt and the
// assemblies can be rebuilt; the file she uploaded cannot, and without it the only way to correct a parse is to
// find the file again and lose the title, the date and the place in the shelf (#42).
const SourcesDir = "sources"

// MaxSourceBytes bounds one retained source. It is the upload cap (ingest.MaxUpload, which a test keeps equal),
// so a file the server accepted is a file it can keep and nothing larger is ever written.
const MaxSourceBytes = 25 << 20

// ErrNoSource is a document with no retained source: a paste has none, a document added before sources were
// kept has none, and one whose file was removed by hand has none. It is the answer to "can this be re-read from
// what she gave", never a corruption: the text and everything in the database are whole without it.
var ErrNoSource = errors.New("there is no saved copy of the file this was made from")

// ErrSourceLeft is a delete that succeeded for the document but could not remove its source file. The document
// is gone; the file is a harmless orphan, named in the error so it can be removed by hand.
var ErrSourceLeft = errors.New("the document was deleted, but its saved file could not be removed")

// safeID is what a document id may be before it is joined to a path. Real ids are sixteen hex digits; the
// store's own tests use others, and nothing with a separator or a dot is ever one.
var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// sourcePath is where a document's source is kept, or "" for an id that cannot be a file name.
func (s *Store) sourcePath(id string) string {
	if !safeID.MatchString(id) {
		return ""
	}
	return filepath.Join(filepath.Dir(s.path), SourcesDir, id)
}

// sourceRef is what docs.source_ref holds for a kept source: the path relative to the data directory, so the
// database and the directory can move together.
func sourceRef(id string) string { return SourcesDir + "/" + id }

// writeSource writes data to path atomically: a temporary file in the same directory, flushed, then renamed, so
// a reader and a crash both see the whole file or none of it.
func writeSource(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".incoming-*")
	if err != nil {
		return fmt.Errorf("create a file in %s: %w", dir, err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(fmt.Errorf("write %s: %w", path, err))
	}
	if err := tmp.Chmod(FileMode); err != nil {
		return fail(fmt.Errorf("protect %s: %w", path, err))
	}
	if err := tmp.Sync(); err != nil {
		return fail(fmt.Errorf("flush %s: %w", path, err))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("place %s: %w", path, err)
	}
	return nil
}

// Source returns the bytes a document was made from. ErrNoSource when it has none to give, for any of the three
// reasons: it was pasted, it predates sources, or the file is gone. A missing file is not an error to report as
// damage, and nothing re-creates it from anywhere else.
func (s *Store) Source(ctx context.Context, id string) ([]byte, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	var ref string
	err := s.readDB().QueryRowContext(ctx, `SELECT source_ref FROM docs WHERE id = ?`, id).Scan(&ref)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read source of %s: %w", id, err)
	}
	path := s.sourcePath(id)
	if ref == "" || path == "" {
		return nil, ErrNoSource
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoSource
	}
	if err != nil {
		return nil, fmt.Errorf("read the saved file of %s: %w", id, err)
	}
	return data, nil
}

// afterDeleteCommit is a test seam: it runs between a delete's commit and the removal of its moved-aside source,
// the window in which a re-add of the same text must not lose its file.
var afterDeleteCommit func()

// renameSource moves a kept source aside during a delete. A variable so a test can make it fail, which a
// permission trick cannot do when the tests run as root.
var renameSource = os.Rename
