package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Hit is one sentence of a document that a search found.
type Hit struct {
	ChunkIdx   int
	ChapterIdx int
	// Word is the index, among the sentence's words, of the first one that matches the first thing typed, which
	// is where a link built from the hit lands (D46). It is 0 when none can be told apart, which is still the
	// right sentence.
	Word int
	// Start and End are the sentence's offsets into the document's text, the one coordinate space (D25), so a
	// hit opens the way a bookmark does.
	Start int
	End   int
	Text  string
}

// MaxQueryTerms bounds a query: more words than this are not a thing a person types, and each is a join. A query
// over it is refused, not shortened, because a shortened one would return sentences that lack a word typed.
const MaxQueryTerms = 12

// ErrTooManyTerms is a query with more than MaxQueryTerms words or phrases.
var ErrTooManyTerms = errors.New("that search has too many words; use a few")

// Search finds the sentences of one document that hold every word of query, in document order, at most limit.
// more says there were further hits than were returned.
//
// The words are quoted before they reach FTS5, so what a reader types is words and never query syntax: a
// hyphen, a quote or the word NOT does not turn into an operator or an error. A phrase in double quotes is kept
// as one. The last word, when it is not quoted, also matches as a prefix, so the results follow the typing.
func (s *Store) Search(ctx context.Context, docID, query string, limit int) (hits []Hit, more bool, err error) {
	terms, err := parseQuery(query)
	if err != nil || len(terms) == 0 {
		return nil, false, err
	}
	if limit < 1 {
		limit = 20
	}
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx,
		`SELECT k.idx, c.idx, k.start_off, k.end_off, k.text
		 FROM chunks_fts f JOIN chunks k ON k.rowid = f.rowid JOIN chapters c ON c.id = k.chapter_id
		 WHERE chunks_fts MATCH ? AND f.doc_id = ? ORDER BY k.idx LIMIT ?`, matchOf(terms), docID, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("search %s: %w", docID, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ChunkIdx, &h.ChapterIdx, &h.Start, &h.End, &h.Text); err != nil {
			return nil, false, fmt.Errorf("read a hit of %s: %w", docID, err)
		}
		h.Word = firstMatchingWord(h.Text, terms[0])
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

// term is one word or one quoted phrase of a query. prefix is set only on the last term when it was typed bare.
type term struct {
	text   string
	prefix bool
}

// parseQuery reads what a person typed into terms: bare words, and phrases in double quotes. An unclosed quote
// runs to the end. Anything with no letter or digit in it is not a term.
func parseQuery(query string) ([]term, error) {
	var terms []term
	var word strings.Builder
	inQuote := false
	tooMany := false
	flush := func(quoted bool) {
		text := strings.TrimSpace(word.String())
		word.Reset()
		if !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			return
		}
		if len(terms) >= MaxQueryTerms {
			tooMany = true
			return
		}
		terms = append(terms, term{text: text, prefix: !quoted})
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
	if tooMany {
		return nil, ErrTooManyTerms
	}
	// Only the last term follows the typing: an earlier word is a whole word.
	for i := range terms[:max(len(terms)-1, 0)] {
		terms[i].prefix = false
	}
	return terms, nil
}

// matchOf is the FTS5 expression for the terms: each in double quotes with any quote inside doubled, ANDed, the
// last bare one a prefix.
func matchOf(terms []term) string {
	parts := make([]string, len(terms))
	for i, t := range terms {
		parts[i] = `"` + strings.ReplaceAll(t.text, `"`, `""`) + `"`
		if t.prefix {
			parts[i] += "*"
		}
	}
	return strings.Join(parts, " ")
}

// MatchExpr turns what a person typed into an FTS5 query that cannot be anything but words. It returns "" for a
// query with no word in it, and ErrTooManyTerms for one with more than MaxQueryTerms.
func MatchExpr(query string) (string, error) {
	terms, err := parseQuery(query)
	if err != nil {
		return "", err
	}
	return matchOf(terms), nil
}

// tokens splits text the way the index does, near enough to find a word in a sentence: lowercase, accents
// removed, and a break at anything that is not a letter or a digit, so "cat's" and "cat’s" are both "cat", "s".
func tokens(text string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(text)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			cur.WriteRune(r)
		default:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// firstMatchingWord is the index of the word of the sentence at which the term begins: the first place where the
// term's whole run of tokens appears in a row, the last one only a prefix when the term is a prefix one. A
// phrase, "well-known" and "cat's" are all several tokens, and an earlier word that shares only the first of
// them is not where the hit is. The words are the sentence's whitespace-separated words, which is what a
// position counts.
func firstMatchingWord(sentence string, t term) int {
	want := tokens(t.text)
	if len(want) == 0 {
		return 0
	}
	var seq []string // every token of the sentence in order
	var wordOf []int // and the word each came from
	for i, w := range strings.Fields(sentence) {
		for _, tok := range tokens(w) {
			seq = append(seq, tok)
			wordOf = append(wordOf, i)
		}
	}
	for i := 0; i+len(want) <= len(seq); i++ {
		ok := true
		for j, w := range want {
			got := seq[i+j]
			last := j == len(want)-1
			if got != w && (!last || !t.prefix || !strings.HasPrefix(got, w)) {
				ok = false
				break
			}
		}
		if ok {
			return wordOf[i]
		}
	}
	return 0
}
