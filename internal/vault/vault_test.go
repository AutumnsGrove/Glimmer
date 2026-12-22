package vault

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// fixed is the clock the signature tests sign at.
var fixed = time.Date(2026, 12, 21, 3, 4, 5, 0, time.UTC)

// The expected values below were computed by an independent SigV4 implementation (Python's stdlib hmac and
// hashlib) over the same inputs, and the signer is checked against AWS's published S3 GET Object example in
// docs. The credentials are placeholder strings, not a key: the published example uses an AWS-shaped key id and
// gitleaks would rightly read that as a leak.
func TestSignatureIsTheSigV4HeaderForTheseInputs(t *testing.T) {
	in := signingInput{
		method:       http.MethodGet,
		canonicalURI: "/glimmer-backups/audio/ab/abcdef0123456789.mp3",
		headers: map[string]string{
			"host":                 "account.r2.cloudflarestorage.com",
			"x-amz-content-sha256": emptyPayloadSHA256,
			"x-amz-date":           "20261221T030405Z",
		},
		region:  region,
		service: "s3",
		keyID:   "glimmer-test-key",
		secret:  "glimmer-test-secret",
		at:      fixed,
	}
	canonical, signed := in.canonicalRequest()
	wantCanonical := "GET\n/glimmer-backups/audio/ab/abcdef0123456789.mp3\n\n" +
		"host:account.r2.cloudflarestorage.com\n" +
		"x-amz-content-sha256:" + emptyPayloadSHA256 + "\n" +
		"x-amz-date:20261221T030405Z\n\n" +
		"host;x-amz-content-sha256;x-amz-date\n" + emptyPayloadSHA256
	if canonical != wantCanonical {
		t.Errorf("canonical request =\n%q\nwant\n%q", canonical, wantCanonical)
	}
	if signed != "host;x-amz-content-sha256;x-amz-date" {
		t.Errorf("signed headers = %q", signed)
	}
	got := sigV4(in)
	want := "AWS4-HMAC-SHA256 Credential=glimmer-test-key/20261221/auto/s3/aws4_request, " +
		"SignedHeaders=host;x-amz-content-sha256;x-amz-date, " +
		"Signature=1da3017442a06d78bd03d6c37297538adf406862822eb71481a64c19371bb2a5"
	if got != want {
		t.Errorf("authorization =\n%s\nwant\n%s", got, want)
	}
}

// client points a Client at a fake endpoint. The tests build it directly because FromEnv wants https and a
// test server speaks http.
func client(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &Client{
		base:   mustParse(t, srv.URL),
		bucket: DefaultBucket,
		keyID:  "glimmer-test-key",
		secret: "glimmer-test-secret",
		http:   srv.Client(),
		now:    func() time.Time { return fixed },
	}, srv
}

func TestFetchGetsOneObjectWithASignature(t *testing.T) {
	var got *http.Request
	c, _ := client(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3 audio bytes"))
	})
	body, err := c.Fetch(context.Background(), "audio/ab/abcdef0123456789.mp3")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer func() { _ = body.Close() }()
	audio, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(audio) != "ID3 audio bytes" {
		t.Errorf("body = %q", audio)
	}
	if got.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", got.Method)
	}
	if got.URL.Path != "/glimmer-backups/audio/ab/abcdef0123456789.mp3" {
		t.Errorf("path = %s", got.URL.Path)
	}
	if got.Header.Get("X-Amz-Date") != "20261221T030405Z" {
		t.Errorf("x-amz-date = %q", got.Header.Get("X-Amz-Date"))
	}
	if got.Header.Get("X-Amz-Content-Sha256") != emptyPayloadSHA256 {
		t.Errorf("x-amz-content-sha256 = %q", got.Header.Get("X-Amz-Content-Sha256"))
	}
	auth := got.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=glimmer-test-key/20261221/auto/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=") {
		t.Errorf("authorization = %q", auth)
	}
}

func TestFetchEscapesKeysAndRefusesTraversal(t *testing.T) {
	var path string
	c, _ := client(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		_, _ = w.Write([]byte("ok"))
	})
	body, err := c.Fetch(context.Background(), "audio/a b/$x.mp3")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	_ = body.Close()
	if path != "/glimmer-backups/audio/a%20b/%24x.mp3" {
		t.Errorf("escaped path = %q", path)
	}
	for _, key := range []string{"", "/audio/x.mp3", "audio//x.mp3", "audio/../db/x.mp3", "audio/x/", "."} {
		if _, err := c.Fetch(context.Background(), key); err == nil {
			t.Errorf("Fetch(%q) was allowed, want refused", key)
		}
	}
}

func TestFetchReportsANotFoundAsErrNotFound(t *testing.T) {
	c, _ := client(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "<Error><Code>NoSuchKey</Code></Error>", http.StatusNotFound)
	})
	_, err := c.Fetch(context.Background(), "audio/ab/missing.mp3")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestFetchReportsAnErrorStatusWithItsDetail(t *testing.T) {
	c, _ := client(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
	})
	_, err := c.Fetch(context.Background(), "audio/ab/x.mp3")
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want a plain failure", err)
	}
	if !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "AccessDenied") {
		t.Errorf("error %q does not name the status and the detail", err)
	}
}

func TestFromEnv(t *testing.T) {
	full := map[string]string{
		EnvURL:    "https://account.r2.cloudflarestorage.com/",
		EnvKeyID:  "key id",
		EnvSecret: "secret",
	}
	c, err := FromEnv(full)
	if err != nil {
		t.Fatalf("FromEnv(full): %v", err)
	}
	if c == nil || c.Bucket() != DefaultBucket {
		t.Fatalf("client = %v, want one on the default bucket", c)
	}

	withBucket := map[string]string{
		EnvURL:    full[EnvURL],
		EnvBucket: "other-bucket",
		EnvKeyID:  full[EnvKeyID],
		EnvSecret: full[EnvSecret],
	}
	if c, err := FromEnv(withBucket); err != nil || c == nil || c.Bucket() != "other-bucket" {
		t.Errorf("FromEnv(with bucket) = %v, %v", c, err)
	}

	if c, err := FromEnv(map[string]string{}); err != nil || c != nil {
		t.Errorf("FromEnv(empty) = %v, %v, want nil, nil", c, err)
	}
	if c, err := FromEnv(map[string]string{EnvURL: "  "}); err != nil || c != nil {
		t.Errorf("FromEnv(blank) = %v, %v, want nil, nil", c, err)
	}

	half := []map[string]string{
		{EnvURL: full[EnvURL]},
		{EnvKeyID: "key", EnvSecret: "secret"},
		{EnvURL: full[EnvURL], EnvKeyID: "key"},
	}
	for _, env := range half {
		if c, err := FromEnv(env); err == nil || c != nil {
			t.Errorf("FromEnv(%v) = %v, %v, want an error and no client", env, c, err)
		}
	}

	bad := map[string]string{EnvURL: "http://account.r2.cloudflarestorage.com", EnvKeyID: "k", EnvSecret: "s"}
	if c, err := FromEnv(bad); err == nil || c != nil {
		t.Errorf("FromEnv(http) = %v, %v, want an error and no client", c, err)
	} else if strings.Contains(err.Error(), "account.r2.cloudflarestorage.com") {
		t.Errorf("the error echoed the configured URL: %v", err)
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return u
}
