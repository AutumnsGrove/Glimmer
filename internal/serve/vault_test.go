package serve

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/narrate"
)

// failingVault is a vault whose every fetch fails the way a refused token or a dead endpoint does.
type failingVault struct{ err error }

func (f failingVault) Fetch(context.Context, string) (io.ReadCloser, error) { return nil, f.err }

// TestAVaultFailureIsLoggedAndNotLeakedToTheClient: a cold recording the vault could not supply is a 503 that
// says only that (D63). The reason (a 403 on the read-only token, a timeout, an R2 error body) is the operator's
// and belongs in the log, not in a response to the browser.
func TestAVaultFailureIsLoggedAndNotLeakedToTheClient(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, "One sentence only.")["id"].(string)
	w.narrateAndWait(t, id, `{}`)
	segID := narrate.SegmentID("One sentence only.", narrate.SegmentSpecJSON(narrate.DefaultModel, narrate.DefaultVoice))
	seg, err := w.store.Segment(t.Context(), segID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(w.dir, seg.AudioPath)); err != nil {
		t.Fatal(err)
	}

	var logged bytes.Buffer
	w.api.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	w.api.Narrate.Vault = failingVault{err: errors.New("403 Forbidden: <Error><Code>AccessDenied</Code></Error>")}

	rec := w.do(t, http.MethodGet, "/audio/segment/"+segID, "")

	wantStatus(t, rec, http.StatusServiceUnavailable)
	body := decodeBody[map[string]string](t, rec)["error"]
	if !strings.Contains(body, "could not be fetched from the vault") {
		t.Errorf("the 503 does not say what happened: %q", body)
	}
	if strings.Contains(body, "403") || strings.Contains(body, "AccessDenied") || strings.Contains(body, seg.AudioPath) {
		t.Errorf("the 503 leaked the vault's answer: %q", body)
	}
	if !strings.Contains(logged.String(), "AccessDenied") || !strings.Contains(logged.String(), "/audio/segment/") {
		t.Errorf("the server log does not carry the failure and the request: %q", logged.String())
	}
}
