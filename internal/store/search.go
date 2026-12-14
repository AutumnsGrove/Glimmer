package store

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

// Hit is one sentence of a document that a search found.
type Hit struct {
	ChunkIdx   int
	ChapterIdx int
	// Start and End are the sentence's offsets into the document's text, the one coordinate space (D25), so a
	// hit opens the way a bookmark does.
	Start int
	End   int
	Text  string
}

// MaxQueryTerms bounds a query: more words than this are not a thing a person types, and each is a join.
const MaxQueryTerms = 12

// Search finds the sentences of one document that hold every word of query, in document order, at most limit.
// more says there were further hits than were returned.
//
// The words are quoted before they reach FTS5, so what a reader types is words and never query syntax: a
// hyphen, a quote or the word NOT does not turn into an operator or an error. A phrase in double quotes is kept
// as one. The last word, when it is not quoted, also matches as a prefix, so the results follow the typing.
func (s *Store) Search(ctx context.Context, docID, query string, limit int) (hits []Hit, more bool, err error) {
	match := MatchExpr(query)
	if match == "" {
		return nil, false, nil
	}
	if limit < 1 {
		limit = 20
	}
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT k.idx, c.idx, k.start_off, k.end_off, k.text
		 FROM chunks_fts f JOIN chunks k ON k.rowid = f.rowid JOIN chapters c ON c.id = k.chapter_id
		 WHERE chunks_fts MATCH ? AND f.doc_id = ? ORDER BY k.idx LIMIT ?`, match, docID, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("search %s: %w", docID, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ChunkIdx, &h.ChapterIdx, &h.Start, &h.End, &h.Text); err != nil {
			return nil, false, fmt.Errorf("read a hit of %s: %w", docID, err)
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("search %s: %w", docID, err)
	}
	if len(hits) > limit {
		hits, more = hits[:limit], true
	}
	return hits, more, nil
}

// MatchExpr turns what a person typed into an FTS5 query that cannot be anything but words: each word or
// quoted phrase is wrapped in double quotes with any quote inside it doubled, they are ANDed, and the last bare
// word is a prefix. It returns "" for a query with no word in it.
func MatchExpr(query string) string {
	var parts []string
	var word strings.Builder
	inQuote := false
	bare := -1 // index in parts of the last unquoted word
	flush := func(quoted bool) {
		text := strings.TrimSpace(word.String())
		word.Reset()
		if !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			return
		}
		if len(parts) >= MaxQueryTerms {
			return
		}
		parts = append(parts, `"`+strings.ReplaceAll(text, `"`, `""`)+`"`)
		if quoted {
			bare = -1
		} else {
			bare = len(parts) - 1
		}
	}
	for _, r := range query {
		switch {
		case r == '"':
			flush(inQuote)
			inQuote = !inQuote
		case unicode.IsSpace(r) && !inQuote:
			flush(false)
		default:
			word.WriteRune(r)
		}
	}
	flush(inQuote)
	if len(parts) == 0 {
		return ""
	}
	if bare == len(parts)-1 {
		parts[bare] += "*"
	}
	return strings.Join(parts, " ")
}
