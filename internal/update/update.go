// Package update is the app's half of the update handshake (D20, D42). It only writes the two signal files
// the watcher watches and reads the three it leaves: it never calls GHCR, never touches Docker, and never
// changes what the box runs. The watcher is deploy/watcher/update.sh and the rules are docs/UPDATE.md.
package update

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SilentAfter is how long a heartbeat may be quiet before the watcher is called silent. The tick is every
// ten minutes, so three missed ticks is a watcher that is not running.
const SilentAfter = 30 * time.Minute

var (
	// ErrNotConfigured is GLIMMER_SIGNAL_DIR unset: the app has no update folder, and updates are managed on
	// the box instead.
	ErrNotConfigured = errors.New("this app is not configured with an update folder")
	// ErrUnavailable is a configured folder that is not there, usually a missing compose mount.
	ErrUnavailable = errors.New("the update folder is not there")
	// ErrPending is a request already waiting for the watcher, or a run in progress.
	ErrPending = errors.New("an update is already requested")
)

// Signal is the folder shared with the watcher.
type Signal struct {
	dir string
}

// New returns the handshake for dir. An empty dir means "not configured" rather than an error.
func New(dir string) *Signal {
	return &Signal{dir: strings.TrimSpace(dir)}
}

// Configured reports whether an update folder is set.
func (s *Signal) Configured() bool { return s.dir != "" }

// Dir is the folder, for a log line. Nothing else should need it.
func (s *Signal) Dir() string { return s.dir }

// Available is the watcher's answer to a check.
type Available struct {
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	LatestDigest    string `json:"latest_digest"`
	CheckedAt       string `json:"checked_at"`
	UpdateAvailable bool   `json:"update_available"`
}

// Result is what happened to the last update run.
type Result struct {
	Status     string `json:"status"`
	Detail     string `json:"detail"`
	Target     string `json:"target"`
	FinishedAt string `json:"finished_at"`
}

// State is what the Settings screen draws.
type State struct {
	Configured bool       `json:"configured"`
	Watcher    string     `json:"watcher"`
	Heartbeat  string     `json:"heartbeat"`
	Available  *Available `json:"available"`
	Result     *Result    `json:"result"`
	// Pending is true while a signal file is waiting for the watcher, or a run is holding it.
	Pending bool `json:"pending"`
}

// State reads the three files and the two signals. A missing file is not an error: a box that has never
// checked or updated has nothing to say yet.
func (s *Signal) State(now time.Time) State {
	st := State{Configured: s.Configured(), Watcher: "silent"}
	if !st.Configured {
		return st
	}
	st.Available = s.available()
	st.Result = s.result()
	if at, ok := s.heartbeat(); ok {
		st.Heartbeat = at.Format(time.RFC3339)
		// A heartbeat from the future is a clock that moved, not a dead watcher.
		if now.Sub(at) <= SilentAfter {
			st.Watcher = "alive"
		}
	}
	st.Pending = s.pending()
	return st
}

// RequestCheck asks the watcher to look up the newest digest. It changes nothing about the running box.
func (s *Signal) RequestCheck() error {
	if err := s.ready(); err != nil {
		return err
	}
	if s.pending() {
		return ErrPending
	}
	return s.write("check", "check\n")
}

// RequestApply asks the watcher to move to the newest image, which is the one destructive action the app can
// start and only after the screen has asked.
func (s *Signal) RequestApply() error {
	if err := s.ready(); err != nil {
		return err
	}
	if s.pending() {
		return ErrPending
	}
	return s.write("requested", "latest\n")
}

// ready checks the handshake can run at all.
func (s *Signal) ready() error {
	if !s.Configured() {
		return ErrNotConfigured
	}
	info, err := os.Stat(s.dir)
	if err != nil || !info.IsDir() {
		return ErrUnavailable
	}
	return nil
}

func (s *Signal) path(name string) string { return filepath.Join(s.dir, name) }

func (s *Signal) pending() bool {
	for _, name := range []string{"check", "requested"} {
		if _, err := os.Stat(s.path(name)); err == nil {
			return true
		}
	}
	return false
}

// write is the one way a signal file appears: a temporary name, then a rename, so the watcher never sees
// half of one. The watcher writes its own files the same way.
func (s *Signal) write(name, content string) error {
	tmp := s.path("." + name + ".tmp")
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

func (s *Signal) available() *Available {
	var a Available
	if !s.read("available.json", &a) {
		return nil
	}
	a.Current, a.Latest = clean(a.Current), clean(a.Latest)
	a.LatestDigest, a.CheckedAt = clean(a.LatestDigest), clean(a.CheckedAt)
	return &a
}

func (s *Signal) result() *Result {
	var r Result
	if !s.read("result", &r) {
		return nil
	}
	r.Status, r.Detail = clean(r.Status), clean(r.Detail)
	r.Target, r.FinishedAt = clean(r.Target), clean(r.FinishedAt)
	return &r
}

func (s *Signal) heartbeat() (time.Time, bool) {
	b, err := os.ReadFile(s.path("heartbeat"))
	if err != nil {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	if err != nil {
		return time.Time{}, false
	}
	return at.UTC(), true
}

// read parses one file, after replacing every control character with a space. The watcher already escapes
// its own output, but a hand-edited file or a provider's log copy may carry a raw tab, and a single one makes
// the whole file invalid JSON (AGENTS.md, the tab in Docker's log).
func (s *Signal) read(name string, into any) bool {
	b, err := os.ReadFile(s.path(name))
	if err != nil {
		return false
	}
	for i := range b {
		if b[i] < 0x20 {
			b[i] = ' '
		}
	}
	return json.Unmarshal(b, into) == nil
}

// clean replaces control characters that arrived as JSON escapes (\t, \n) with spaces too, because the
// response itself must not carry one.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 {
			return ' '
		}
		return r
	}, s)
}
