package serve

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/update"
)

func TestTheSystemEndpointSaysTheBuildAndWhetherUpdatesAreConfigured(t *testing.T) {
	w := newWorld(t)
	body := decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/system", ""))
	if body["version"] != testStamp {
		t.Errorf("version = %v, want the same stamp /healthz reports (%s)", body["version"], testStamp)
	}
	if body["updates_configured"] != false {
		t.Errorf("updates_configured = %v, want false before a folder is set", body["updates_configured"])
	}

	w.api.Signal = update.New(t.TempDir())
	body = decodeBody[map[string]any](t, w.do(t, http.MethodGet, "/api/v1/system", ""))
	if body["updates_configured"] != true {
		t.Errorf("updates_configured = %v, want true with a folder", body["updates_configured"])
	}
}

func TestAnUnconfiguredAppRefusesToAskForAnUpdate(t *testing.T) {
	w := newWorld(t)
	st := decodeBody[update.State](t, w.do(t, http.MethodGet, "/api/v1/system/update", ""))
	if st.Configured || st.Watcher != "silent" {
		t.Errorf("state = %+v, want unconfigured and silent", st)
	}
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/check", "{}"), http.StatusServiceUnavailable)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/apply", "{}"), http.StatusServiceUnavailable)
}

func TestCheckAndApplyWriteTheSignalsAndRefuseASecond(t *testing.T) {
	w := newWorld(t)
	path := t.TempDir()
	w.api.Signal = update.New(path)

	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/check", "{}"), http.StatusAccepted)
	if b, err := os.ReadFile(filepath.Join(path, "check")); err != nil || string(b) != "check\n" {
		t.Fatalf("check file = %q, %v", b, err)
	}
	// A second request while the first waits is a conflict, not a queue.
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/check", "{}"), http.StatusConflict)
	os.Remove(filepath.Join(path, "check"))

	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/apply", "{}"), http.StatusAccepted)
	if b, err := os.ReadFile(filepath.Join(path, "requested")); err != nil || string(b) != "latest\n" {
		t.Fatalf("requested file = %q, %v", b, err)
	}
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/apply", "{}"), http.StatusConflict)
	if st := decodeBody[update.State](t, w.do(t, http.MethodGet, "/api/v1/system/update", "")); !st.Pending {
		t.Errorf("state = %+v, want pending while a request waits", st)
	}
}

func TestAMissingUpdateFolderIsA503ThatSaysWhatToDo(t *testing.T) {
	w := newWorld(t)
	w.api.Signal = update.New(filepath.Join(t.TempDir(), "missing"))
	rec := w.do(t, http.MethodPost, "/api/v1/system/update/check", "{}")
	wantStatus(t, rec, http.StatusServiceUnavailable)
	if !strings.Contains(rec.Body.String(), "mounts update-signal") {
		t.Errorf("the 503 does not say what to do: %s", rec.Body.String())
	}
}

func TestTheUpdateStateReadsTheWatchersFilesAndStripsControlCharacters(t *testing.T) {
	w := newWorld(t)
	path := t.TempDir()
	w.api.Signal = update.New(path)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	w.api.Now = func() time.Time { return now }
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(path, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("available.json", `{"current":"r12.a","latest":"r13.b","latest_digest":"sha256:aa","checked_at":"2026-12-13T11:55:00Z","update_available":true}`)
	write("result", "{\"status\":\"failed\",\"detail\":\"a tab\tin the log\",\"target\":\"sha256:bb\",\"finished_at\":\"2026-12-13T11:00:00Z\"}")
	write("heartbeat", "2026-12-13T11:58:00Z\n")

	st := decodeBody[update.State](t, w.do(t, http.MethodGet, "/api/v1/system/update", ""))
	if !st.Configured {
		t.Error("a configured folder read as unconfigured")
	}
	if st.Watcher != "alive" {
		t.Errorf("watcher = %q, want alive", st.Watcher)
	}
	if st.Available == nil || !st.Available.UpdateAvailable || st.Available.Latest != "r13.b" {
		t.Errorf("available = %+v", st.Available)
	}
	if st.Result == nil || st.Result.Status != "failed" {
		t.Fatalf("result = %+v", st.Result)
	}
	if st.Result.Detail != "a tab in the log" {
		t.Errorf("detail = %q, want the tab turned into a space", st.Result.Detail)
	}
}

// The two POSTs are the only writes with no fields, so a page on any site could post to them with a simple
// request. The origin check and the JSON body close that.
func TestAnUpdatePostIsSameOriginOnly(t *testing.T) {
	w := newWorld(t)
	path := t.TempDir()
	w.api.Signal = update.New(path)

	rec := w.do(t, http.MethodPost, "/api/v1/system/update/apply", "{}", "Sec-Fetch-Site", "cross-site")
	wantStatus(t, rec, http.StatusForbidden)
	if _, err := os.Stat(filepath.Join(path, "requested")); err == nil {
		t.Error("a cross-site apply wrote the request file")
	}

	rec = w.do(t, http.MethodPost, "/api/v1/system/update/apply", "{}", "Origin", "https://elsewhere.example")
	wantStatus(t, rec, http.StatusForbidden)

	// A same-origin post still needs the JSON object, so a form body and an empty body are refused.
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/apply", ""), http.StatusBadRequest)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/apply", "check="), http.StatusBadRequest)
	wantStatus(t, w.do(t, http.MethodPost, "/api/v1/system/update/apply", "{}", "Origin", "https://example.com"), http.StatusAccepted)
}
