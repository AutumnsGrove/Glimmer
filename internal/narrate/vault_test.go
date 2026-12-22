package narrate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/vault"
)

// fakeVault is the vault as a test sees it: objects served from memory, every key it was asked for, and an
// error to answer with when a test needs the fetch to fail.
type fakeVault struct {
	mu      sync.Mutex
	objects map[string][]byte
	err     error
	calls   []string
}

func (f *fakeVault) Fetch(_ context.Context, key string) (io.ReadCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, key)
	if f.err != nil {
		return nil, f.err
	}
	data, ok := f.objects[key]
	if !ok {
		return nil, vault.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (f *fakeVault) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// narrateOne records a single sentence and returns the document and the segment that holds it.
func narrateOne(t *testing.T, r *rig, text string) (audioPath string, audio []byte, docID string) {
	t.Helper()
	r.start(t)
	doc := r.add(t, text)
	job, _, err := r.svc.Narrate(t.Context(), doc.ID, defaultSpec)
	if err != nil {
		t.Fatal(err)
	}
	r.await(t, job.ID, store.JobDone)
	seg, err := r.store.Segment(t.Context(), SegmentID(text, SegmentSpecJSON(DefaultModel, DefaultVoice)))
	if err != nil {
		t.Fatal(err)
	}
	audio, err = os.ReadFile(filepath.Join(r.dir, seg.AudioPath))
	if err != nil {
		t.Fatal(err)
	}
	return seg.AudioPath, audio, doc.ID
}

// TestAColdSegmentIsFetchedFromTheVault is the vault's whole reason for existing (PLAN.md, "The vault"): a
// recording the working set has evicted comes back from R2 and the chapter plays, with no second synthesis.
func TestAColdSegmentIsFetchedFromTheVault(t *testing.T) {
	r := newRig(t)
	const text = "One cold sentence."
	audioPath, audio, docID := narrateOne(t, r, text)
	spent := len(r.voice.spoken())

	if err := os.Remove(filepath.Join(r.dir, audioPath)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(r.dir, AssemblyDir)); err != nil {
		t.Fatal(err)
	}
	fv := &fakeVault{objects: map[string][]byte{audioPath: audio}}
	r.svc.Vault = fv

	tl, err := r.svc.Timeline(t.Context(), docID, 0, defaultSpec)
	if err != nil {
		t.Fatalf("Timeline with a cold segment: %v", err)
	}
	if tl.Audio == "" || len(tl.Words) == 0 {
		t.Fatalf("timeline = %+v, want audio and words", tl)
	}
	if got := fv.asked(); !slices.Equal(got, []string{audioPath}) {
		t.Errorf("vault keys asked for = %v, want [%s]", got, audioPath)
	}
	back, err := os.ReadFile(filepath.Join(r.dir, audioPath))
	if err != nil {
		t.Fatalf("the fetched segment is not in the working set: %v", err)
	}
	if !bytes.Equal(back, audio) {
		t.Error("the fetched segment is not the recording the vault holds")
	}
	if len(r.voice.spoken()) != spent {
		t.Error("a cold segment was answered by synthesising again, which spends money to recover something already paid for")
	}
}

// TestAColdRenditionIsFetchedFromTheVault covers the paid whole-chapter files: those cannot be rebuilt for free,
// so a missing one has to come back from the vault too.
func TestAColdRenditionIsFetchedFromTheVault(t *testing.T) {
	r := newRig(t)
	const key = "audio/renditions/abcdef0123456789.mp3"
	fv := &fakeVault{objects: map[string][]byte{key: []byte("paid chapter audio")}}
	r.svc.Vault = fv

	f, err := r.svc.OpenAudio(t.Context(), key)
	if err != nil {
		t.Fatalf("OpenAudio on a cold rendition: %v", err)
	}
	defer func() { _ = f.Close() }()
	got, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "paid chapter audio" {
		t.Errorf("audio = %q", got)
	}
	if fv.asked() == nil {
		t.Error("the vault was not asked for the rendition")
	}
}

func TestAMissingRecordingTheVaultDoesNotHaveStaysAMissingRecording(t *testing.T) {
	r := newRig(t)
	audioPath, _, docID := narrateOne(t, r, "Another sentence.")
	if err := os.Remove(filepath.Join(r.dir, audioPath)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(r.dir, AssemblyDir)); err != nil {
		t.Fatal(err)
	}
	r.svc.Vault = &fakeVault{objects: map[string][]byte{}}

	_, err := r.svc.Timeline(t.Context(), docID, 0, defaultSpec)
	if !errors.Is(err, ErrAudioMissing) {
		t.Fatalf("error = %v, want ErrAudioMissing", err)
	}
}

func TestAVaultFailureIsReportedAndLeavesNoFile(t *testing.T) {
	r := newRig(t)
	audioPath, _, docID := narrateOne(t, r, "A third sentence.")
	if err := os.Remove(filepath.Join(r.dir, audioPath)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(r.dir, AssemblyDir)); err != nil {
		t.Fatal(err)
	}
	r.svc.Vault = &fakeVault{err: errors.New("403 Forbidden")}

	_, err := r.svc.Timeline(t.Context(), docID, 0, defaultSpec)
	if !errors.Is(err, ErrVaultFetch) {
		t.Fatalf("error = %v, want ErrVaultFetch", err)
	}
	if _, statErr := os.Stat(filepath.Join(r.dir, audioPath)); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("a failed fetch left a file behind: %v", statErr)
	}
	entries, err := os.ReadDir(filepath.Dir(filepath.Join(r.dir, audioPath)))
	if err == nil {
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) == ".tmp" {
				t.Errorf("a failed fetch left a temp file behind: %s", entry.Name())
			}
		}
	}
}

// TestAnAssemblyIsNeverFetchedFromTheVault: an assembly is a cache the next timeline request rebuilds from its
// segments, and the bucket never held one (docs/BACKUP.md 1).
func TestAnAssemblyIsNeverFetchedFromTheVault(t *testing.T) {
	r := newRig(t)
	fv := &fakeVault{objects: map[string][]byte{}}
	r.svc.Vault = fv

	_, err := r.svc.OpenAudio(t.Context(), filepath.Join(AssemblyDir, "0123456789abcdef.mp3"))
	if !errors.Is(err, ErrAudioMissing) {
		t.Fatalf("error = %v, want ErrAudioMissing", err)
	}
	if len(fv.asked()) != 0 {
		t.Errorf("the vault was asked for %v, want nothing for an assembly", fv.asked())
	}
}
