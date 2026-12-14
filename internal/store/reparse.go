package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// ErrBusy is a document with a recording in progress. A reparse replaces the sentences a recording is about,
// so it waits until the job is done or stopped rather than pulling them out from under it.
var ErrBusy = errors.New("a recording of this document is in progress")

// ErrTextTaken is a reparse whose new text is the text of a different document. Ids are the hash of the text
// (D11), so two documents cannot hold the same words; saying so is better than merging two shelves.
var ErrTextTaken = errors.New("another document already has exactly that text")

// What became of a place that was remapped, for the report.
const (
	PlaceNone    = "none"    // there was no saved place
	PlaceKept    = "kept"    // the same sentence and word
	PlaceMoved   = "moved"   // the same words, found somewhere else
	PlaceChapter = "chapter" // the words are gone, so the start of the chapter that held them
)

// ReparseReport is what a reparse did, in numbers she can be told.
type ReparseReport struct {
	TextChanged  bool
	OldChapters  int
	NewChapters  int
	OldChunks    int
	NewChunks    int
	OldWords     int
	NewWords     int
	Position     string
	Bookmarks    Remapped
	Annotations  Remapped
	ChunksReused int // sentences whose text the new parse shares with the old one: their recordings stay valid
}

// Remapped counts what happened to a kind of mark: Kept where it was, Moved with its words, Stale where its
// words are gone. A stale mark is kept, not dropped, and says so when it is read.
type Remapped struct {
	Kept  int
	Moved int
	Stale int
}

// Reparse replaces a document's chapters and chunks with nd's, in one transaction, keeping its id, title,
// source kind, creation date and everything she made on it: the position, the bookmarks and the highlights are
// remapped into the new text by their words (#42, D48). Any failure leaves the old document whole.
//
// The kept source is not read here: the caller has parsed it, and nd carries the result. nd's chapter and
// chunk ids must be built from id, not from the new text's own hash.
func (s *Store) Reparse(ctx context.Context, id string, nd NewDocument, now time.Time) (ReparseReport, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReparseReport{}, fmt.Errorf("begin reparse of %s: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()

	var old Document
	err = tx.QueryRowContext(ctx, `SELECT title, author, source_ref, text, word_count FROM docs WHERE id = ?`, id).
		Scan(&old.Title, &old.Author, &old.SourceRef, &old.Text, &old.WordCount)
	if errors.Is(err, sql.ErrNoRows) {
		return ReparseReport{}, ErrNotFound
	}
	if err != nil {
		return ReparseReport{}, fmt.Errorf("read %s before reparse: %w", id, err)
	}
	if old.SourceRef == "" {
		return ReparseReport{}, ErrNoSource
	}
	var running int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE doc_id = ? AND state IN (?, ?)`,
		id, JobQueued, JobRunning).Scan(&running); err != nil {
		return ReparseReport{}, fmt.Errorf("count jobs of %s: %w", id, err)
	}
	if running > 0 {
		return ReparseReport{}, ErrBusy
	}
	var other string
	switch err = tx.QueryRowContext(ctx, `SELECT id FROM docs WHERE text_hash = ? AND id <> ?`, nd.TextHash, id).Scan(&other); {
	case err == nil:
		return ReparseReport{}, ErrTextTaken
	case !errors.Is(err, sql.ErrNoRows):
		return ReparseReport{}, fmt.Errorf("look up the new text of %s: %w", id, err)
	}
	nd.ID = id

	before, err := readMarks(ctx, tx, id)
	if err != nil {
		return ReparseReport{}, err
	}

	// What the paid recordings cost is written down before their chapters go, because the rows that say so hang
	// on them. The audio is cut for the old text, so it is not carried; the money was spent all the same.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO retired_spend (doc_id, chapter_idx, cost_micros, retired_at)
		 SELECT c.doc_id, c.idx, SUM(r.cost_micros), ? FROM renditions r JOIN chapters c ON c.id = r.chapter_id
		 WHERE c.doc_id = ? GROUP BY c.idx HAVING SUM(r.cost_micros) > 0`, Stamp(now), id); err != nil {
		return ReparseReport{}, fmt.Errorf("keep what the recordings of %s cost: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE retired_spend SET chapter_idx = MIN(chapter_idx, ?) WHERE doc_id = ?`,
		max(len(nd.Chapters)-1, 0), id); err != nil {
		return ReparseReport{}, fmt.Errorf("place what the recordings of %s cost: %w", id, err)
	}

	// Chunks and chapters go, and with them by cascade the position, the bookmarks, the assemblies and the
	// renditions that hung on them. Everything that cascaded is in `before` or is rebuildable.
	if _, err := tx.ExecContext(ctx, `DELETE FROM chunks WHERE doc_id = ?`, id); err != nil {
		return ReparseReport{}, fmt.Errorf("remove the old sentences of %s: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chapters WHERE doc_id = ?`, id); err != nil {
		return ReparseReport{}, fmt.Errorf("remove the old chapters of %s: %w", id, err)
	}
	title := old.Title
	if strings.TrimSpace(title) == "" {
		title = nd.Title
	}
	// A source that names an author gives the row one; one that names nobody leaves what the row had.
	author := strings.TrimSpace(nd.Author)
	if author == "" {
		author = old.Author
	}
	if _, err := tx.ExecContext(ctx, `UPDATE docs SET title = ?, author = ?, text = ?, text_hash = ?, word_count = ? WHERE id = ?`,
		title, author, nd.Text, nd.TextHash, nd.WordCount, id); err != nil {
		return ReparseReport{}, fmt.Errorf("update %s: %w", id, err)
	}
	if err := insertParts(ctx, tx, nd); err != nil {
		return ReparseReport{}, err
	}

	rep := ReparseReport{
		TextChanged: old.Text != nd.Text,
		OldChapters: len(before.chapters), NewChapters: len(nd.Chapters),
		OldChunks: len(before.chunks), NewChunks: len(nd.Chunks),
		OldWords: old.WordCount, NewWords: nd.WordCount,
		Position: PlaceNone,
	}
	rep.ChunksReused = sharedChunks(before.chunks, nd.Chunks)
	if err := restoreMarks(ctx, tx, id, before, nd, &rep); err != nil {
		return ReparseReport{}, err
	}
	if err := tx.Commit(); err != nil {
		return ReparseReport{}, fmt.Errorf("commit reparse of %s: %w", id, err)
	}
	return rep, nil
}

// marks is everything of hers that a reparse has to carry across.
type marks struct {
	text      string
	chapters  []Chapter
	chunks    []Chunk
	position  *Position
	bookmarks []Bookmark
	notes     []Annotation
}

func readMarks(ctx context.Context, tx *sql.Tx, id string) (marks, error) {
	var m marks
	if err := tx.QueryRowContext(ctx, `SELECT text FROM docs WHERE id = ?`, id).Scan(&m.text); err != nil {
		return m, fmt.Errorf("read the text of %s: %w", id, err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT idx, title, level, start_off, end_off FROM chapters WHERE doc_id = ? ORDER BY idx`, id)
	if err != nil {
		return m, fmt.Errorf("read the chapters of %s: %w", id, err)
	}
	for rows.Next() {
		var c Chapter
		if err = rows.Scan(&c.Idx, &c.Title, &c.Level, &c.Start, &c.End); err != nil {
			_ = rows.Close()
			return m, fmt.Errorf("scan a chapter of %s: %w", id, err)
		}
		m.chapters = append(m.chapters, c)
	}
	if err = rows.Close(); err != nil {
		return m, err
	}
	rows, err = tx.QueryContext(ctx,
		`SELECT k.idx, c.idx, k.start_off, k.end_off, k.text FROM chunks k JOIN chapters c ON c.id = k.chapter_id
		 WHERE k.doc_id = ? ORDER BY k.idx`, id)
	if err != nil {
		return m, fmt.Errorf("read the sentences of %s: %w", id, err)
	}
	for rows.Next() {
		var k Chunk
		if err = rows.Scan(&k.Idx, &k.ChapterIdx, &k.Start, &k.End, &k.Text); err != nil {
			_ = rows.Close()
			return m, fmt.Errorf("scan a sentence of %s: %w", id, err)
		}
		m.chunks = append(m.chunks, k)
	}
	if err = rows.Close(); err != nil {
		return m, err
	}

	var p Position
	var stamp string
	err = tx.QueryRowContext(ctx,
		`SELECT k.idx, c.idx, p.word_idx, p.updated_at FROM positions p JOIN chunks k ON k.id = p.chunk_id
		 JOIN chapters c ON c.id = k.chapter_id WHERE p.doc_id = ?`, id).Scan(&p.ChunkIdx, &p.ChapterIdx, &p.WordIdx, &stamp)
	switch {
	case err == nil:
		p.UpdatedAt = parseStamp(stamp)
		m.position = &p
	case !errors.Is(err, sql.ErrNoRows):
		return m, fmt.Errorf("read the position of %s: %w", id, err)
	}

	rows, err = tx.QueryContext(ctx,
		`SELECT b.id, k.idx, c.idx, b.word_idx, b.note, b.created_at FROM bookmarks b
		 JOIN chunks k ON k.id = b.chunk_id JOIN chapters c ON c.id = k.chapter_id
		 WHERE b.doc_id = ? ORDER BY k.idx, b.word_idx, b.created_at, b.id`, id)
	if err != nil {
		return m, fmt.Errorf("read the bookmarks of %s: %w", id, err)
	}
	for rows.Next() {
		var b Bookmark
		var created string
		if err = rows.Scan(&b.ID, &b.ChunkIdx, &b.ChapterIdx, &b.WordIdx, &b.Note, &created); err != nil {
			_ = rows.Close()
			return m, fmt.Errorf("scan a bookmark of %s: %w", id, err)
		}
		b.DocID, b.CreatedAt = id, parseStamp(created)
		m.bookmarks = append(m.bookmarks, b)
	}
	if err = rows.Close(); err != nil {
		return m, err
	}

	rows, err = tx.QueryContext(ctx, `SELECT id, start_off, end_off, quote FROM annotations WHERE doc_id = ? ORDER BY start_off, id`, id)
	if err != nil {
		return m, fmt.Errorf("read the highlights of %s: %w", id, err)
	}
	for rows.Next() {
		var a Annotation
		if err = rows.Scan(&a.ID, &a.Start, &a.End, &a.Quote); err != nil {
			_ = rows.Close()
			return m, fmt.Errorf("scan a highlight of %s: %w", id, err)
		}
		m.notes = append(m.notes, a)
	}
	return m, rows.Close()
}

// restoreMarks writes the position, the bookmarks and the highlights back against the new text.
func restoreMarks(ctx context.Context, tx *sql.Tx, id string, before marks, nd NewDocument, rep *ReparseReport) error {
	chunkID := make([]string, len(nd.Chunks))
	for i, k := range nd.Chunks {
		chunkID[i] = k.ID
	}
	to := remapper{
		oldText: before.text, oldChunks: before.chunks, oldChapters: before.chapters,
		newText: nd.Text, newChunks: nd.Chunks, newChapters: nd.Chapters,
	}

	if p := before.position; p != nil && len(nd.Chunks) > 0 {
		at := to.place(p.ChunkIdx, p.WordIdx)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO positions (doc_id, chunk_id, word_idx, updated_at) VALUES (?, ?, ?, ?)`,
			id, chunkID[at.chunk], at.word, Stamp(p.UpdatedAt)); err != nil {
			return fmt.Errorf("restore the position of %s: %w", id, err)
		}
		rep.Position = at.how
	}
	for _, b := range before.bookmarks {
		if len(nd.Chunks) == 0 {
			break
		}
		at := to.place(b.ChunkIdx, b.WordIdx)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO bookmarks (id, doc_id, chunk_id, word_idx, note, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			b.ID, id, chunkID[at.chunk], at.word, b.Note, Stamp(b.CreatedAt)); err != nil {
			return fmt.Errorf("restore bookmark %s: %w", b.ID, err)
		}
		switch at.how {
		case PlaceKept:
			rep.Bookmarks.Kept++
		case PlaceMoved:
			rep.Bookmarks.Moved++
		default:
			rep.Bookmarks.Stale++
		}
	}
	for _, a := range before.notes {
		start, end, how := to.span(a)
		if how != PlaceKept {
			if _, err := tx.ExecContext(ctx, `UPDATE annotations SET start_off = ?, end_off = ? WHERE id = ?`, start, end, a.ID); err != nil {
				return fmt.Errorf("restore highlight %s: %w", a.ID, err)
			}
		}
		switch how {
		case PlaceKept:
			rep.Annotations.Kept++
		case PlaceMoved:
			rep.Annotations.Moved++
		default:
			rep.Annotations.Stale++
		}
	}
	return nil
}

// sharedChunks counts the new sentences whose exact text an old one had. Segments are keyed by text and voice,
// so those are the sentences a reparse will not have to record again.
func sharedChunks(old, now []Chunk) int {
	had := make(map[string]struct{}, len(old))
	for _, k := range old {
		had[k.Text] = struct{}{}
	}
	n := 0
	for _, k := range now {
		if _, ok := had[k.Text]; ok {
			n++
		}
	}
	return n
}

// remapper finds, in a new parse, where a place or a span of the old one went. It works from the words, never
// from the old offsets, because a parse that changed can have moved every offset.
type remapper struct {
	oldText     string
	oldChunks   []Chunk
	oldChapters []Chapter
	newText     string
	newChunks   []Chunk
	newChapters []Chapter
}

type placed struct {
	chunk int // index into the new chunks
	word  int
	how   string
}

// span is where a highlight's quote is in the new text: where it was, or the occurrence nearest to it, or
// nowhere, in which case it is returned unchanged and called stale, so it is still there and still says so.
func (r remapper) span(a Annotation) (start, end int, how string) {
	if a.Start >= 0 && a.End <= len(r.newText) && a.Start < a.End && r.newText[a.Start:a.End] == a.Quote {
		return a.Start, a.End, PlaceKept
	}
	if p := nearest(r.newText, a.Quote, a.Start); p >= 0 {
		return p, p + len(a.Quote), PlaceMoved
	}
	return a.Start, a.End, PlaceChapter
}

// place maps a sentence and a word of the old parse to the new one. First the same sentence is looked for
// whole; then the first word at or after the saved one that survives, with the few words after it so that a
// common word is not mistaken for her place; and last the start of the chapter that held it.
func (r remapper) place(chunkIdx, word int) placed {
	if chunkIdx < 0 || chunkIdx >= len(r.oldChunks) {
		return r.chapterStart(0, "")
	}
	oc := r.oldChunks[chunkIdx]
	words := wordStarts(oc.Text)
	if word >= len(words) {
		word = len(words) - 1
	}
	if word < 0 {
		word = 0
	}
	offOf := func(w int) int {
		if len(words) == 0 {
			return oc.Start
		}
		return oc.Start + words[w]
	}

	if p := nearest(r.newText, oc.Text, oc.Start); p >= 0 {
		at := r.at(p + (offOf(word) - oc.Start))
		at.how = PlaceMoved
		if at.chunk == chunkIdx && at.word == word {
			at.how = PlaceKept
		}
		return at
	}
	for w := word; w < len(words); w++ {
		end := min(w+4, len(words))
		phrase := strings.Join(strings.Fields(oc.Text[words[w]:wordEnd(oc.Text, words[end-1])]), " ")
		if p := nearest(r.newText, phrase, offOf(w)); p >= 0 {
			at := r.at(p)
			at.how = PlaceMoved
			return at
		}
	}
	title := ""
	if oc.ChapterIdx >= 0 && oc.ChapterIdx < len(r.oldChapters) {
		title = r.oldChapters[oc.ChapterIdx].Title
	}
	return r.chapterStart(oc.ChapterIdx, title)
}

// at is the sentence and word of the new parse that an offset into the new text falls in. An offset in the gap
// between two sentences is the start of the next one.
func (r remapper) at(off int) placed {
	for i, k := range r.newChunks {
		if off >= k.End {
			continue
		}
		if off <= k.Start {
			return placed{chunk: i}
		}
		return placed{chunk: i, word: len(strings.Fields(r.newText[k.Start:off]))}
	}
	return placed{chunk: len(r.newChunks) - 1}
}

// chapterStart is the first sentence of the new chapter that is the old one: the one with the same title,
// nearest in order, else the one at the same index.
func (r remapper) chapterStart(idx int, title string) placed {
	pick, best := -1, 0
	for i, c := range r.newChapters {
		if title == "" || c.Title != title {
			continue
		}
		if d := abs(i - idx); pick < 0 || d < best {
			pick, best = i, d
		}
	}
	if pick < 0 {
		pick = min(max(idx, 0), len(r.newChapters)-1)
	}
	for i, k := range r.newChunks {
		if k.ChapterIdx >= pick {
			return placed{chunk: i, how: PlaceChapter}
		}
	}
	return placed{chunk: len(r.newChunks) - 1, how: PlaceChapter}
}

// nearest is the byte offset of the occurrence of needle in hay that is closest to around, or -1.
func nearest(hay, needle string, around int) int {
	if needle == "" {
		return -1
	}
	best := -1
	for from := 0; from <= len(hay)-len(needle); {
		i := strings.Index(hay[from:], needle)
		if i < 0 {
			break
		}
		i += from
		if best < 0 || abs(i-around) < abs(best-around) {
			best = i
		}
		from = i + 1
	}
	return best
}

// wordStarts are the byte offsets within s at which each of its words begins, the words strings.Fields makes.
func wordStarts(s string) []int {
	var out []int
	in := false
	for i, r := range s {
		space := unicode.IsSpace(r)
		if !space && !in {
			out = append(out, i)
		}
		in = !space
	}
	return out
}

// wordEnd is the byte offset just past the word that begins at start.
func wordEnd(s string, start int) int {
	for i, r := range s[start:] {
		if unicode.IsSpace(r) {
			return start + i
		}
	}
	return len(s)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
