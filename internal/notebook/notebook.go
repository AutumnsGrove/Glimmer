// Package notebook is Glimmer's half of the shared export shape the notebook's ingest door receives
// (ink docs/EXPORT.md, ink D121). It turns the library into one markdown note per document under
// Literature/Glimmer/, written either to a folder by `glimmer export -out` or sent to POST /api/ingest by
// `glimmer export -push` — one renderer, so the two are the same file.
//
// It is pure: no SQL, no network, no clock. The caller supplies the documents (from the store) and the
// time; the only filesystem and network code lives in WriteDir and Push behind injected paths and clients.
package notebook

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// App is the app name in every frontmatter's source_app and in every section's app marker.
const App = "glimmer"

// ExportVersion is the shared contract version (ink docs/EXPORT.md).
const ExportVersion = 1

// Folder is where Glimmer's notes live in the notebook's vault: things read or listened to.
const Folder = "Literature/Glimmer"

// MaxSlug is the file-name stem cap, matching the notebook's ingest rule.
const MaxSlug = 80

// Chapter is one chapter span of a document's text, in byte offsets.
type Chapter struct {
	Idx        int
	Title      string
	Start, End int
}

// Annotation is one highlight: a byte range of the document's text and an optional note.
type Annotation struct {
	ID         string
	Start, End int
	Quote      string
	Note       string
	Color      string
	UpdatedAt  time.Time
	CreatedAt  time.Time
}

// Document is everything the export needs from one library document.
type Document struct {
	ID          string
	Title       string
	Author      string
	SourceKind  string
	SourceRef   string
	Text        string
	CreatedAt   time.Time
	Chapters    []Chapter
	Annotations []Annotation
}

// Note is one exported item: its vault path, the body sent to the ingest door, the frontmatter metadata,
// and the exact file bytes (frontmatter + body).
type Note struct {
	Path     string
	Title    string
	Body     string
	Metadata map[string]any
	Bytes    []byte
}

// Notes renders every document into a note. Deterministic: documents sort by (created, id) and paths are
// unique within the folder — a title slug that collides with an earlier one appends the document's short
// id (EXPORT.md's rule), case-insensitively.
func Notes(docs []Document) []Note {
	sorted := append([]Document(nil), docs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	used := make(map[string]bool, len(sorted))
	out := make([]Note, 0, len(sorted))
	for _, doc := range sorted {
		title := displayTitle(doc.Title)
		stem := Slug(title)
		path := Folder + "/" + stem + ".md"
		if used[strings.ToLower(path)] {
			path = Folder + "/" + stem + "-" + shortID(doc.ID) + ".md"
		}
		if used[strings.ToLower(path)] {
			path = Folder + "/" + stem + "-" + doc.ID + ".md"
		}
		used[strings.ToLower(path)] = true

		meta := metadataFor(doc)
		body := highlightsBody(doc)
		out = append(out, Note{
			Path:     path,
			Title:    title,
			Body:     body,
			Metadata: meta,
			Bytes:    []byte(frontmatter(title, meta) + body),
		})
	}
	return out
}

func displayTitle(raw string) string {
	if t := strings.TrimSpace(raw); t != "" {
		return t
	}
	return "Untitled"
}

// metadataFor is the frontmatter key/value map for one document (EXPORT.md's keys plus glimmer's own).
func metadataFor(doc Document) map[string]any {
	updated := doc.CreatedAt
	for _, an := range doc.Annotations {
		if an.UpdatedAt.After(updated) {
			updated = an.UpdatedAt
		}
		if an.CreatedAt.After(updated) {
			updated = an.CreatedAt
		}
	}
	meta := map[string]any{
		"aliases":        []string{},
		"created":        rfc3339(doc.CreatedAt),
		"updated":        rfc3339(updated),
		"tags":           []string{},
		"source_app":     App,
		"source_id":      doc.ID,
		"kind":           doc.SourceKind,
		"deleted":        false,
		"export_version": ExportVersion,
	}
	// no source_url: the library keeps the fetched page, not the address (D38, #42), so there is never one
	// to write
	if author := strings.TrimSpace(doc.Author); author != "" {
		meta["glimmer_author"] = author
	}
	return meta
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Slug is the file-name stem for a title: lowercased, runs outside a-z0-9 collapsed to one "-", trimmed,
// at most 80 characters, "untitled" when nothing is left (the notebook's slug rule, ink D121).
func Slug(title string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(title) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > MaxSlug {
		out = strings.TrimRight(out[:MaxSlug], "-")
	}
	if out == "" {
		return "untitled"
	}
	return out
}

// shortID is the id stem a colliding file name carries: the first eight characters when the id is long
// enough, otherwise the whole id.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// d41Order is the shared frontmatter key order (EXPORT.md).
var d41Order = []string{
	"title", "aliases", "created", "updated", "tags", "source_app", "source_id", "source_url", "kind",
	"deleted", "export_version",
}

// frontmatter renders the note's YAML block exactly as the notebook's ingest door composes it: EXPORT.md's
// fixed key order then extras sorted, strings double-quoted, lists inline.
func frontmatter(title string, meta map[string]any) string {
	var b strings.Builder
	b.WriteString("---\n")
	used := map[string]bool{"title": true}
	b.WriteString("title: " + quote(title) + "\n")
	for _, key := range d41Order {
		if key == "title" {
			continue
		}
		v, ok := meta[key]
		if !ok {
			continue
		}
		used[key] = true
		b.WriteString(key + ": " + renderValue(v) + "\n")
	}
	extra := make([]string, 0, len(meta))
	for key := range meta {
		if !used[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	for _, key := range extra {
		b.WriteString(key + ": " + renderValue(meta[key]) + "\n")
	}
	b.WriteString("---\n")
	return b.String()
}

func renderValue(v any) string {
	switch x := v.(type) {
	case string:
		return quote(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", x)
	case []string:
		parts := make([]string, 0, len(x))
		for _, s := range x {
			parts = append(parts, quote(s))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return quote(fmt.Sprint(x))
	}
}

// quote double-quotes a string as one safe YAML scalar: quotes, backslashes, control characters and the
// Unicode line breaks are escaped, nothing else is touched.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
				fmt.Fprintf(&b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// highlightsBody is the managed section the notebook replaces on every re-send: her highlights and notes
// in text order, grouped under their chapter, each a blockquote with its note and an hl comment carrying
// the stable id and colour (EXPORT.md). A stale mark keeps its place with stale=true. A document with no
// annotations has no section at all.
func highlightsBody(doc Document) string {
	if len(doc.Annotations) == 0 {
		return ""
	}
	groups := make([][]Annotation, len(doc.Chapters))
	var unplaced []Annotation
	for _, an := range doc.Annotations {
		i := chapterFor(an.Start, doc.Chapters)
		if i < 0 {
			unplaced = append(unplaced, an)
			continue
		}
		groups[i] = append(groups[i], an)
	}
	var b strings.Builder
	b.WriteString("<!-- app:" + App + " section=highlights -->\n")
	writeMarks(&b, doc.Text, unplaced)
	for i, ch := range doc.Chapters {
		if len(groups[i]) == 0 {
			continue
		}
		b.WriteString("### " + chapterHeading(ch) + "\n\n")
		writeMarks(&b, doc.Text, groups[i])
	}
	b.WriteString("<!-- /app -->\n")
	return b.String()
}

// chapterFor is the chapter an offset belongs to: the one whose span holds it, else the last one that
// begins at or before it (an offset in the paragraph break between chapters belongs to the one before).
func chapterFor(offset int, chapters []Chapter) int {
	found := -1
	for i, c := range chapters {
		if offset >= c.Start && offset < c.End {
			return i
		}
		if c.Start <= offset {
			found = i
		}
	}
	return found
}

func chapterHeading(c Chapter) string {
	title := strings.TrimSpace(c.Title)
	title = strings.Join(strings.Fields(title), " ")
	if title != "" {
		return title
	}
	return fmt.Sprintf("Chapter %d", c.Idx+1)
}

func quoteAt(text string, start, end int) string {
	if start < 0 || end > len(text) || start >= end {
		return ""
	}
	return text[start:end]
}

// writeMarks renders highlights in their stored order: quote blockquote, the hl comment, then her note as
// the paragraph after it.
func writeMarks(b *strings.Builder, text string, list []Annotation) {
	for _, an := range list {
		for _, line := range strings.Split(an.Quote, "\n") {
			if line == "" {
				b.WriteString(">\n")
				continue
			}
			fmt.Fprintf(b, "> %s\n", escapeMarkdownLine(line))
		}
		stale := ""
		if quoteAt(text, an.Start, an.End) != an.Quote {
			stale = " stale=true"
		}
		id := markerToken(an.ID, "highlight")
		color := markerToken(an.Color, "amber")
		fmt.Fprintf(b, "<!-- hl id=%s color=%s%s -->\n", id, color, stale)
		if note := strings.TrimSpace(an.Note); note != "" {
			b.WriteString("\n")
			b.WriteString(neutraliseMarkers(note))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
}

var (
	markerStartRE = regexp.MustCompile(`^<!-- app:[a-z0-9-]+ section=[a-z0-9-]+ -->$`)
	markerEndRE   = regexp.MustCompile(`^<!-- /app -->$`)
)

// neutraliseMarkers keeps her own words from closing or opening a managed section: a line that would read as
// a section marker on its own (surrounding whitespace ignored, the same rule the notebook's ingest parser
// uses) has its leading "<" written as &lt;, which renders as the same text and can never be a marker. Quotes
// and chapter headings are already prefixed ("> ", "### "), so only raw paragraphs need it.
func neutraliseMarkers(text string) string {
	if !strings.Contains(text, "<!--") {
		return text
	}
	lines := strings.Split(text, "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if markerStartRE.MatchString(trimmed) || markerEndRE.MatchString(trimmed) {
			lines[i] = strings.Replace(line, "<", "&lt;", 1)
			changed = true
		}
	}
	if !changed {
		return text
	}
	return strings.Join(lines, "\n")
}

// markerToken keeps an id or colour to the plain token the hl comment expects ([A-Za-z0-9_-]), turning
// anything else into "-" and falling back when nothing is left, so an id can never end the comment early or
// carry a section marker into the file.
func markerToken(raw, fallback string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		keep := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
		if keep || c == '-' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('-')
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return fallback
	}
	return out
}

// escapeMarkdownLine keeps a quote line from becoming a heading or a list inside the blockquote it sits in.
// The quote is the document's words, not the writer's Markdown, so a leading marker is escaped, not trusted.
func escapeMarkdownLine(line string) string {
	if line == "" {
		return ""
	}
	switch line[0] {
	case '#', '-', '*', '+', '>', '=':
		return "\\" + line
	}
	digits := 0
	for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	if digits > 0 && digits < len(line) && (line[digits] == '.' || line[digits] == ')') {
		return "\\" + line
	}
	return line
}
