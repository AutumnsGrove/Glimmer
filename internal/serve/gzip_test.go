package serve

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func gzipTestHandler() http.Handler {
	return gzipJSON(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/audio" {
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("raw"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"text": strings.Repeat("word ", 100)})
	}))
}

func TestGzipJSONCompresses(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/j", nil)
	req.Header.Set("Accept-Encoding", "br, gzip")
	rec := httptest.NewRecorder()
	gzipTestHandler().ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("no gzip: %v", rec.Header())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if !strings.Contains(string(body), "word word") {
		t.Fatalf("bad body %q", body)
	}
}

func TestGzipSkipsWhenNotAskedOrNotJSON(t *testing.T) {
	for _, c := range []struct{ path, ae string }{{"/j", ""}, {"/j", "gzip;q=0"}, {"/j", "gzip; Q=0.0"}, {"/audio", "gzip"}} {
		req := httptest.NewRequestWithContext(context.Background(), "GET", c.path, nil)
		req.Header.Set("Accept-Encoding", c.ae)
		rec := httptest.NewRecorder()
		gzipTestHandler().ServeHTTP(rec, req)
		if rec.Header().Get("Content-Encoding") != "" {
			t.Errorf("%v: unexpected encoding", c)
		}
	}
}

func TestGzipTakesAPartialQuality(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/j", nil)
	req.Header.Set("Accept-Encoding", "gzip;q=0.5")
	rec := httptest.NewRecorder()
	gzipTestHandler().ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("q=0.5 is a yes, got %v", rec.Header())
	}
}

func TestGzipKeepsReadFromForUncompressedCopies(t *testing.T) {
	var w http.ResponseWriter = &gzipWriter{ResponseWriter: httptest.NewRecorder()}
	if _, ok := w.(io.ReaderFrom); !ok {
		t.Fatal("the wrapper must implement io.ReaderFrom so sendfile still applies")
	}
}
