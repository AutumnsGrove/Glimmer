package serve

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The shell must be revalidated and the hashed assets may be kept forever. Without this the box was free to
// serve a release and the browser free to keep painting the one before it, which on 2026-12-13 made a real
// deploy look like it had not happened at all.
func TestTheShellIsRevalidatedAndTheAssetsAreImmutable(t *testing.T) {
	handler := New(Options{Version: testStamp, Static: testBuild()})

	// Every request behind the lock carries the header `tailscale serve` would have set.
	authed := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	authed.Header.Set(identityHeader, "autumn@grove.place")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, authed)
	if rec.Code != http.StatusOK {
		t.Fatalf("the shell = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("shell Cache-Control = %q, want no-cache", got)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("the shell has no ETag, so a browser has nothing to revalidate against")
	}

	// Offering the ETag back must be a 304, not the document again.
	conditional := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	conditional.Header.Set(identityHeader, "autumn@grove.place")
	conditional.Header.Set("If-None-Match", etag)
	again := httptest.NewRecorder()
	handler.ServeHTTP(again, conditional)
	if again.Code != http.StatusNotModified {
		t.Errorf("conditional GET of the shell = %d, want 304", again.Code)
	}

	// A deep link is the shell, so it carries the shell's headers and validator.
	deep := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/read/some-document", nil)
	deep.Header.Set(identityHeader, "autumn@grove.place")
	deepRec := httptest.NewRecorder()
	handler.ServeHTTP(deepRec, deep)
	if got := deepRec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("deep link Cache-Control = %q, want no-cache", got)
	}
	if deepRec.Header().Get("ETag") != etag {
		t.Errorf("deep link ETag = %q, want the shell's", deepRec.Header().Get("ETag"))
	}

	// A hashed asset is immutable forever.
	asset := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_app/immutable/app.js", nil)
	asset.Header.Set(identityHeader, "autumn@grove.place")
	assetRec := httptest.NewRecorder()
	handler.ServeHTTP(assetRec, asset)
	if got := assetRec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("asset Cache-Control = %q, want the immutable one", got)
	}
}

// The worker script is the one file the browser asks for again to discover a release. It is not a hashed
// asset, so it must revalidate like the shell and never be kept for a year.
func TestTheServiceWorkerIsRevalidated(t *testing.T) {
	handler := New(Options{Version: testStamp, Static: testBuild()})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/service-worker.js", nil)
	req.Header.Set(identityHeader, "autumn@grove.place")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("service-worker.js = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("service-worker.js Cache-Control = %q, want no-cache", got)
	}
}

// The immutable header belongs to the file that is served, not to the path that was asked for. An asset
// URL that misses falls back to the shell, and a shell kept for a year under an asset URL is the stale
// build this all exists to prevent.
func TestAMissingAssetIsTheShellAndNotImmutable(t *testing.T) {
	handler := New(Options{Version: testStamp, Static: testBuild()})

	for _, path := range []string{
		"/_app/immutable/gone.js",
		"/_app/immutable/also/gone.css",
	} {
		// The mux cleans an unclean path before this handler sees it, so the miss is the case to pin.
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.Header.Set(identityHeader, "autumn@grove.place")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d, want the shell as 200 (%s)", path, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s Cache-Control = %q, want no-cache", path, got)
		}
		if rec.Header().Get("ETag") == "" {
			t.Errorf("%s is the shell, so it carries the shell's ETag", path)
		}
		if !strings.Contains(rec.Body.String(), "<!doctype html>") {
			t.Errorf("%s body = %q, want the shell document", path, rec.Body.String())
		}
	}
}
