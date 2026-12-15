package serve

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/AutumnsGrove/glimmer/internal/store"
)

// The two bounds a highlight has, in bytes. A highlight longer than this is a whole paragraph, which is not
// what a highlight is; a note longer than this is a document in the wrong field.
const (
	maxAnnotationBytes        = 4000
	maxAnnotationsPerDocument = 5000
)

// The four mark colors, which are the frontend's own (mockups/README.md), kept apart from the pill color.
var markColors = map[string]bool{"sky": true, "rose": true, "green": true, "violet": true}

type annotationJSON struct {
	ID    string `json:"id"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Quote string `json:"quote"`
	Note  string `json:"note"`
	Color string `json:"color"`
	// Stale is true when the document's text no longer holds this quote at these offsets, which a reparse
	// can cause (#42). A stale annotation is still returned and exported; it is never dropped or hidden.
	Stale     bool   `json:"stale"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// quoteAt is the text an offset range holds now, or "" when the range no longer fits the text.
func quoteAt(text string, start, end int) string {
	if start < 0 || end > len(text) || start >= end {
		return ""
	}
	return text[start:end]
}

func annotationView(a store.Annotation, text string) annotationJSON {
	return annotationJSON{
		ID: a.ID, Start: a.Start, End: a.End, Quote: a.Quote, Note: a.Note, Color: a.Color,
		Stale:     quoteAt(text, a.Start, a.End) != a.Quote,
		CreatedAt: stamp(a.CreatedAt), UpdatedAt: stamp(a.UpdatedAt),
	}
}

func (a *API) listAnnotations(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	doc, err := a.Store.Document(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	list, err := a.Store.Annotations(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]annotationJSON, 0, len(list))
	for _, an := range list {
		out = append(out, annotationView(an, doc.Text))
	}
	writeJSON(w, http.StatusOK, map[string]any{"annotations": out})
}

// addAnnotation writes a highlight over a range the document has. The server fills the quote from the text,
// so a client cannot store a quote the document does not hold.
func (a *API) addAnnotation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Start *int   `json:"start"`
		End   *int   `json:"end"`
		Color string `json:"color"`
		Note  string `json:"note"`
	}
	if !decode(w, r, maxSmallBody, &in) {
		return
	}
	if in.Start == nil || in.End == nil {
		writeError(w, http.StatusBadRequest, `send {"start": N, "end": N, "color": "sky"} with byte offsets`)
		return
	}
	if !markColors[in.Color] {
		writeError(w, http.StatusBadRequest, "a highlight's color is one of sky, rose, green or violet")
		return
	}
	if len(in.Note) > maxAnnotationBytes {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("a note is at most %d bytes", maxAnnotationBytes))
		return
	}
	id := r.PathValue("id")
	doc, err := a.Store.Document(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	start, end := *in.Start, *in.End
	switch {
	case start < 0 || end <= start:
		writeError(w, http.StatusBadRequest, "a highlight needs a start before its end")
		return
	case end > len(doc.Text):
		writeError(w, http.StatusBadRequest, "the end of the highlight is past the end of the text")
		return
	case end-start > maxAnnotationBytes:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("a highlight is at most %d bytes", maxAnnotationBytes))
		return
	case !utf8.ValidString(doc.Text[start:end]):
		writeError(w, http.StatusBadRequest, "a highlight starts or ends inside a character")
		return
	}
	limit := a.MaxAnnotations
	if limit <= 0 {
		limit = maxAnnotationsPerDocument
	}
	made, err := a.Store.AddAnnotation(r.Context(), store.Annotation{
		ID: newID(), DocID: id, Start: start, End: end, Quote: doc.Text[start:end], Note: in.Note, Color: in.Color,
	}, a.now(), limit)
	if err != nil {
		if errors.Is(err, store.ErrTooMany) {
			writeError(w, http.StatusConflict, fmt.Sprintf("this document already has %d annotations, which is the limit", limit))
			return
		}
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/annotations/"+made.ID)
	writeJSON(w, http.StatusCreated, annotationView(made, doc.Text))
}

// patchAnnotation changes a highlight's color and note. The offsets never move.
func (a *API) patchAnnotation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !hexID.MatchString(id) {
		writeError(w, http.StatusNotFound, "that annotation does not exist, or has been deleted")
		return
	}
	var in struct {
		Color *string `json:"color"`
		Note  *string `json:"note"`
	}
	if !decode(w, r, maxSmallBody, &in) {
		return
	}
	if in.Color == nil && in.Note == nil {
		writeError(w, http.StatusBadRequest, "send a color, a note, or both")
		return
	}
	if in.Color != nil && !markColors[*in.Color] {
		writeError(w, http.StatusBadRequest, "a highlight's color is one of sky, rose, green or violet")
		return
	}
	if in.Note != nil && len(*in.Note) > maxAnnotationBytes {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("a note is at most %d bytes", maxAnnotationBytes))
		return
	}
	existing, err := a.Store.Annotation(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	color, note := existing.Color, existing.Note
	if in.Color != nil {
		color = *in.Color
	}
	if in.Note != nil {
		note = *in.Note
	}
	updated, err := a.Store.UpdateAnnotation(r.Context(), id, color, note, a.now())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	doc, err := a.Store.Document(r.Context(), existing.DocID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, annotationView(updated, doc.Text))
}

func (a *API) deleteAnnotation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !hexID.MatchString(id) {
		writeError(w, http.StatusNotFound, "that annotation does not exist, or has been deleted")
		return
	}
	if err := a.Store.DeleteAnnotation(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "that annotation does not exist, or has been deleted")
			return
		}
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// exportAnnotations is the only door out of the library: one document of Markdown a person can drop into an
// Obsidian vault. Chapters in book order, annotations in text order inside a chapter, a chapter with none left
// out, and a stale annotation kept with a note that its text has changed.
func (a *API) exportAnnotations(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	doc, err := a.Store.Document(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	chapters, err := a.Store.Chapters(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	list, err := a.Store.Annotations(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	body := renderAnnotationsMarkdown(doc, chapters, list)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="annotations.md"`)
	_, _ = w.Write([]byte(body))
}

// renderAnnotationsMarkdown is the export's shape (docs/API.md 5c). It is pure so the golden test can pin it.
// Every annotation is placed in a chapter, because the text is never allowed to vanish: an offset in the
// paragraph break between two chapters belongs to the chapter it follows, and only an offset before the first
// chapter (or a document with none) has no chapter at all.
func renderAnnotationsMarkdown(doc store.Document, chapters []store.Chapter, list []store.Annotation) string {
	groups := make([][]store.Annotation, len(chapters))
	var unplaced []store.Annotation
	for _, an := range list {
		i := chapterFor(an.Start, chapters)
		if i < 0 {
			unplaced = append(unplaced, an)
			continue
		}
		groups[i] = append(groups[i], an)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", doc.Title)
	writeMarkBlocks(&b, doc.Text, unplaced)
	for i, c := range chapters {
		if len(groups[i]) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n", chapterName(c))
		writeMarkBlocks(&b, doc.Text, groups[i])
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// chapterFor is the chapter an offset belongs to: the one whose span holds it, else the last one that begins at
// or before it. The chapter spans are adjacent but leave the paragraph break between them out (text.Assemble),
// so an offset in that break would otherwise belong to no chapter and its annotation would be dropped.
func chapterFor(offset int, chapters []store.Chapter) int {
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

// writeMarkBlocks writes one annotation after another: its quote as a blockquote, whether the text has moved,
// its note, and the id a reparse can hold on to. An empty slice writes nothing.
func writeMarkBlocks(b *strings.Builder, text string, list []store.Annotation) {
	for _, an := range list {
		for _, line := range strings.Split(an.Quote, "\n") {
			fmt.Fprintf(b, "> %s\n", escapeMarkdownLine(line))
		}
		b.WriteString("\n")
		if quoteAt(text, an.Start, an.End) != an.Quote {
			b.WriteString("(the text has changed)\n\n")
		}
		if an.Note != "" {
			b.WriteString(an.Note)
			b.WriteString("\n\n")
		}
		fmt.Fprintf(b, "<!-- glimmer: %s -->\n\n", an.ID)
	}
}

func chapterName(c store.Chapter) string {
	if title := strings.TrimSpace(c.Title); title != "" {
		return title
	}
	return fmt.Sprintf("Chapter %d", c.Idx+1)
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
