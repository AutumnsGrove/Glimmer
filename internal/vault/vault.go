// Package vault is the app's read-only view of the audio vault in R2 (PLAN.md, "The vault"; D22).
//
// The box holds a working set; the bucket is the authority. When a recording the database still points at is
// no longer on disk, that is a cache miss and the answer is to fetch it back rather than to record it again.
// The backup job's rclone credential is only on the host, so the app carries a second, read-only token of its
// own, set from GLIMMER_VAULT_URL, GLIMMER_VAULT_KEY_ID and GLIMMER_VAULT_SECRET (D63). With those blank the
// vault fetch is off and a missing recording stays the 503 it has always been.
package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Environment names for the read-only vault token. The bucket is the backup project's own (D22).
const (
	EnvURL    = "GLIMMER_VAULT_URL"
	EnvBucket = "GLIMMER_VAULT_BUCKET"
	EnvKeyID  = "GLIMMER_VAULT_KEY_ID"
	//nolint:gosec // an environment variable's name, not a credential: no value is in the source.
	EnvSecret = "GLIMMER_VAULT_SECRET"
)

// DefaultBucket is the bucket the backup job copies into (docs/BACKUP.md 2). Overridable so a test or a second
// bucket does not need a code change.
const DefaultBucket = "glimmer-backups"

// region is Cloudflare R2's signing region. It is a fixed part of the SigV4 credential scope, not a choice.
const region = "auto"

// fetchTimeout bounds one cold fetch (PLAN.md, "The vault": bounded at 20 s). A chapter is a few megabytes, so
// this is generous for the potato's connection and still short enough that a stuck fetch fails the request
// instead of holding it.
const fetchTimeout = 20 * time.Second

// ErrNotFound is the vault saying it has no such recording. A missing recording is not corruption (AGENTS.md):
// the caller reports the same miss it would for a file it never had.
var ErrNotFound = errors.New("the vault has no such recording")

// Client fetches recordings from the vault bucket over the S3 API. It signs with SigV4 by hand rather than
// pulling in an SDK: the only request it ever makes is a GET of one object by key.
type Client struct {
	// base is the account's S3 endpoint, for example https://<account id>.r2.cloudflarestorage.com.
	base   *url.URL
	bucket string
	keyID  string
	secret string
	http   *http.Client
	now    func() time.Time
}

// FromEnv builds the client from the process environment. No vault variables at all is (nil, nil): the fetch
// is optional. Some but not all of them is an error the caller warns about and carries on without a client,
// because a half-written .env must not stop the library from opening.
func FromEnv(env map[string]string) (*Client, error) {
	rawURL := strings.TrimSpace(env[EnvURL])
	keyID := strings.TrimSpace(env[EnvKeyID])
	secret := strings.TrimSpace(env[EnvSecret])
	bucket := strings.TrimSpace(env[EnvBucket])
	if rawURL == "" && keyID == "" && secret == "" {
		return nil, nil
	}
	if rawURL == "" || keyID == "" || secret == "" {
		return nil, fmt.Errorf("set %s, %s and %s together, or leave all three blank", EnvURL, EnvKeyID, EnvSecret)
	}
	if bucket == "" {
		bucket = DefaultBucket
	}
	u, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		// The value is not echoed: a URL can carry userinfo or a query token, and this error reaches the log and
		// doctor's report, neither of which may print a value (docs/STANDARDS.md 6).
		return nil, fmt.Errorf("%s is not an https:// R2 endpoint (want https://<account id>.r2.cloudflarestorage.com)", EnvURL)
	}
	return &Client{base: u, bucket: bucket, keyID: keyID, secret: secret, http: &http.Client{}, now: time.Now}, nil
}

// Bucket is the bucket this client reads, for a log or a doctor line.
func (c *Client) Bucket() string { return c.bucket }

// Fetch downloads one recording by its path under data/audio, for example "audio/ab/abcdef0123456789.mp3".
// The caller closes the body. A key with a leading slash, an empty segment or a ".." segment is refused rather
// than signed, so no key can ever name an object outside the audio tree.
func (c *Client) Fetch(ctx context.Context, key string) (io.ReadCloser, error) {
	canonicalURI, err := objectPath(c.bucket, key)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	// The timer belongs to the body: a fetch that succeeds but whose reader is then held open must not lose its
	// deadline when this function returns.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.Scheme+"://"+c.base.Host+canonicalURI, nil)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("build vault request for %s: %w", key, err)
	}
	req.URL.RawPath = canonicalURI
	c.sign(req, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("fetch %s from the vault: %w", key, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		cancel()
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%w (%s)", ErrNotFound, key)
	}
	if resp.StatusCode != http.StatusOK {
		cancel()
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		return nil, fmt.Errorf("fetch %s from the vault: %s: %s", key, resp.Status, strings.TrimSpace(string(detail)))
	}
	if resp.ContentLength < 0 {
		cancel()
		_ = resp.Body.Close()
		return nil, fmt.Errorf("fetch %s from the vault: the response has no length", key)
	}
	return &body{ReadCloser: resp.Body, cancel: cancel}, nil
}

// body is the response body with the fetch's context released when it is closed.
type body struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *body) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// objectPath is the canonical URI for one object in path style: "/<bucket>/<key>", each segment percent-encoded
// to the RFC 3986 unreserved set the way S3 expects. Keys are content hashes and slashes today, so the encoding
// is a guard rather than something a real recording needs.
func objectPath(bucket, key string) (string, error) {
	if bucket == "" {
		return "", errors.New("vault: no bucket")
	}
	if key == "" || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
		return "", fmt.Errorf("vault: %q is not a recording key", key)
	}
	segments := append([]string{bucket}, strings.Split(key, "/")...)
	for i, s := range segments {
		if s == "" || s == "." || s == ".." {
			return "", fmt.Errorf("vault: %q is not a recording key", key)
		}
		segments[i] = escapeSegment(s)
	}
	return "/" + strings.Join(segments, "/"), nil
}

// escapeSegment percent-encodes everything outside the unreserved set (A-Z a-z 0-9 - _ . ~), which is the set
// SigV4's canonical URI keeps as-is.
func escapeSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
