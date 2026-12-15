package update_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AutumnsGrove/glimmer/internal/update"
)

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func dir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func TestAnUnconfiguredAppSaysSo(t *testing.T) {
	s := update.New("")
	st := s.State(now)
	if st.Configured || st.Watcher != "silent" || st.Pending || st.Available != nil || st.Result != nil {
		t.Errorf("state = %+v, want an unconfigured, silent, empty state", st)
	}
	if err := s.RequestCheck(); !errors.Is(err, update.ErrNotConfigured) {
		t.Errorf("check on an unconfigured app gave %v, want ErrNotConfigured", err)
	}
}

func TestAMissingFolderIsUnavailable(t *testing.T) {
	s := update.New(filepath.Join(dir(t), "not-there"))
	if err := s.RequestApply(); !errors.Is(err, update.ErrUnavailable) {
		t.Errorf("apply gave %v, want ErrUnavailable", err)
	}
	if st := s.State(now); !st.Configured {
		t.Error("a configured but missing folder read as unconfigured")
	}
}

func TestCheckAndApplyWriteTheOneWordTheWatcherExpects(t *testing.T) {
	path := dir(t)
	s := update.New(path)

	if err := s.RequestCheck(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(path, "check")); err != nil || string(b) != "check\n" {
		t.Errorf("check file = %q, %v", b, err)
	}
	// While a signal is waiting, a second request is refused instead of queued.
	if err := s.RequestApply(); !errors.Is(err, update.ErrPending) {
		t.Errorf("apply while a check waits gave %v, want ErrPending", err)
	}
	os.Remove(filepath.Join(path, "check"))

	if err := s.RequestApply(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(path, "requested")); err != nil || string(b) != "latest\n" {
		t.Errorf("requested file = %q, %v", b, err)
	}
	if st := s.State(now); !st.Pending {
		t.Error("a requested file did not read as pending")
	}
}

func TestStateReadsTheWatchersFiles(t *testing.T) {
	path := dir(t)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(path, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("available.json", `{"current":"r12.abc","latest":"r13.def","latest_digest":"sha256:aa","checked_at":"2026-12-13T11:55:00Z","update_available":true}`)
	write("result", `{"status":"failed","detail":"the new version started but never reported healthy","target":"sha256:bb","finished_at":"2026-12-13T11:00:00Z"}`)
	write("heartbeat", "2026-12-13T11:58:00Z\n")

	st := update.New(path).State(now)
	if !st.Configured || st.Watcher != "alive" || st.Heartbeat != "2026-12-13T11:58:00Z" {
		t.Errorf("state = %+v, want configured, alive, the heartbeat", st)
	}
	if st.Available == nil || !st.Available.UpdateAvailable || st.Available.Latest != "r13.def" {
		t.Errorf("available = %+v", st.Available)
	}
	if st.Result == nil || st.Result.Status != "failed" || st.Result.Detail == "" {
		t.Errorf("result = %+v", st.Result)
	}
}

func TestAnOldHeartbeatIsSilent(t *testing.T) {
	path := dir(t)
	if err := os.WriteFile(filepath.Join(path, "heartbeat"), []byte("2026-12-13T11:20:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := update.New(path).State(now); st.Watcher != "silent" {
		t.Errorf("a heartbeat 40 minutes old read as %q, want silent", st.Watcher)
	}
}

func TestAControlCharacterCannotMakeTheFilesUnreadable(t *testing.T) {
	path := dir(t)
	// A raw tab in the detail: this is the rollback drill's trap, and a JSON decoder refuses a raw control
	// character inside a string. The result must still be read, with the tab become a space.
	if err := os.WriteFile(filepath.Join(path, "result"),
		[]byte("{\"status\":\"ok\",\"detail\":\"up\tto\tr13\",\"target\":\"sha256:aa\",\"finished_at\":\"x\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := update.New(path).State(now)
	if st.Result == nil || st.Result.Detail != "up to r13" {
		t.Errorf("result = %+v, want the tab turned into a space", st.Result)
	}
}
