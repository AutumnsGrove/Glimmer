package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/notebook"
	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/version"
)

// The two names `glimmer export -push` reads. GLIMMER_INGEST_TOKEN is the token minted for glimmer in the
// notebook (`ink ingest-token mint glimmer`, ink docs/INGEST.md) and lives in ~/Glimmer/.env; it is never
// printed, logged or put in an error. Names only in docs.
const (
	exportIngestTokenVar = "GLIMMER_INGEST_TOKEN"
	exportIngestURLVar   = "GLIMMER_INGEST_URL"
)

// runExport is `glimmer export` (ink docs/EXPORT.md, ink D121): the library's documents as the notebook's
// shared markdown shape, one note per document under Literature/Glimmer/. -out writes the standalone files
// and manifest.json into a new or empty directory (no network); -push sends every item to the notebook's
// ingest door with the glimmer token. Both use the same rendered note.
func runExport(ctx context.Context, inv invocation, stdout io.Writer) error {
	if inv.exportOut == "" && !inv.exportPush {
		return errors.New("export: give -out DIR to write the files, -push to send them to the notebook, or both")
	}
	db, err := store.Open(ctx, inv.dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	docs, err := libraryDocs(ctx, db)
	if err != nil {
		return err
	}
	notes := notebook.Notes(docs)

	if inv.exportOut != "" {
		manifest, writeErr := notebook.WriteDir(inv.exportOut, notes, version.Version, time.Now())
		if writeErr != nil {
			return writeErr
		}
		fmt.Fprintf(stdout, "export: wrote %d note(s) and manifest.json to %s\n", len(manifest.Files), inv.exportOut)
	}

	if inv.exportPush {
		baseURL := inv.exportIngest
		if baseURL == "" {
			baseURL = strings.TrimSpace(os.Getenv(exportIngestURLVar))
		}
		results, pushErr := notebook.Push(ctx, &http.Client{Timeout: 30 * time.Second}, baseURL,
			os.Getenv(exportIngestTokenVar), notes)
		if pushErr != nil {
			return pushErr
		}
		failed := 0
		for _, r := range results {
			if r.Failed {
				failed++
				fmt.Fprintf(stdout, "failed    %s  (%s)\n", r.Path, r.Message)
				continue
			}
			fmt.Fprintf(stdout, "%-9s %s\n", r.Result, r.Path)
		}
		fmt.Fprintf(stdout, "export: pushed %d note(s): %d ok, %d failed\n", len(results), len(results)-failed, failed)
		if failed > 0 {
			return fmt.Errorf("export: %d note(s) failed; the notebook left those notes untouched, run again to retry", failed)
		}
	}
	return nil
}

// libraryDocs reads the whole library into the exporter's documents: every document with its chapters and
// annotations. Pages are walked newest first with the store's keyset cursor until a short page ends it.
func libraryDocs(ctx context.Context, db *store.Store) ([]notebook.Document, error) {
	const page = 200
	var out []notebook.Document
	var afterTime time.Time
	afterID := ""
	for {
		summaries, err := db.Documents(ctx, page, afterTime, afterID)
		if err != nil {
			return nil, err
		}
		for _, sm := range summaries {
			doc, docErr := db.Document(ctx, sm.ID)
			if docErr != nil {
				return nil, docErr
			}
			chapters, chapErr := db.Chapters(ctx, doc.ID)
			if chapErr != nil {
				return nil, chapErr
			}
			anns, annErr := db.Annotations(ctx, doc.ID)
			if annErr != nil {
				return nil, annErr
			}
			nd := notebook.Document{
				ID: doc.ID, Title: doc.Title, Author: doc.Author, SourceKind: doc.SourceKind,
				SourceRef: doc.SourceRef, Text: doc.Text, CreatedAt: doc.CreatedAt,
			}
			for _, c := range chapters {
				nd.Chapters = append(nd.Chapters, notebook.Chapter{Idx: c.Idx, Title: c.Title, Start: c.Start, End: c.End})
			}
			for _, a := range anns {
				nd.Annotations = append(nd.Annotations, notebook.Annotation{
					ID: a.ID, Start: a.Start, End: a.End, Quote: a.Quote, Note: a.Note, Color: a.Color,
					CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
				})
			}
			out = append(out, nd)
		}
		if len(summaries) < page {
			break
		}
		last := summaries[len(summaries)-1]
		afterTime, afterID = last.CreatedAt, last.ID
	}
	return out, nil
}
