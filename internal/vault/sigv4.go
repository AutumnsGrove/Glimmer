package vault

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// emptyPayloadSHA256 is the SHA-256 of an empty body. Every request this client makes is a bodyless GET, so the
// payload hash is always this constant.
const emptyPayloadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// amzDateFormat is the ISO 8601 basic format SigV4 asks for in x-amz-date and the credential scope.
const amzDateFormat = "20060102T150405Z"

// sign adds x-amz-date, x-amz-content-sha256 and Authorization to req. The signed headers are the host and the
// two x-amz headers, sorted, which is everything SigV4 requires of a GET with no body and no query.
func (c *Client) sign(req *http.Request, at time.Time) {
	headers := map[string]string{
		"host":                 req.URL.Host,
		"x-amz-content-sha256": emptyPayloadSHA256,
		"x-amz-date":           at.UTC().Format(amzDateFormat),
	}
	req.Header.Set("X-Amz-Date", headers["x-amz-date"])
	req.Header.Set("X-Amz-Content-Sha256", headers["x-amz-content-sha256"])
	uri := req.URL.RawPath
	if uri == "" {
		uri = req.URL.EscapedPath()
	}
	req.Header.Set("Authorization", sigV4(signingInput{
		method:       req.Method,
		canonicalURI: uri,
		headers:      headers,
		region:       region,
		service:      "s3",
		keyID:        c.keyID,
		secret:       c.secret,
		at:           at,
	}))
}

// signingInput is everything one SigV4 signature is made from. It is a struct so the pure functions below can
// be tested against a published example without an HTTP request in the way.
type signingInput struct {
	method       string
	canonicalURI string
	headers      map[string]string
	region       string
	service      string
	keyID        string
	secret       string
	at           time.Time
}

// credentials is the Authorization header's Credential value: key id, date, region, service, terminator.
func (in signingInput) scope() string {
	return in.at.UTC().Format("20060102") + "/" + in.region + "/" + in.service + "/aws4_request"
}

// canonicalRequest is the SigV4 canonical request: method, URI, an empty query, the lowercased sorted headers as
// "name:value\n", the ";"-joined signed header names, and the payload hash.
func (in signingInput) canonicalRequest() (request, signedHeaders string) {
	names := make([]string, 0, len(in.headers))
	values := make(map[string]string, len(in.headers))
	for name, value := range in.headers {
		lower := strings.ToLower(name)
		names = append(names, lower)
		values[lower] = value
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		b.WriteString(name + ":" + strings.TrimSpace(values[name]) + "\n")
	}
	return strings.Join([]string{
		in.method,
		in.canonicalURI,
		"",
		b.String(),
		strings.Join(names, ";"),
		emptyPayloadSHA256,
	}, "\n"), strings.Join(names, ";")
}

// stringToSign is the SigV4 string to sign: algorithm, timestamp, scope, and the hash of the canonical request.
func (in signingInput) stringToSign(canonical string) string {
	sum := sha256.Sum256([]byte(canonical))
	return strings.Join([]string{
		"AWS4-HMAC-SHA256",
		in.at.UTC().Format(amzDateFormat),
		in.scope(),
		hex.EncodeToString(sum[:]),
	}, "\n")
}

// sigV4 signs the input and returns the Authorization header value.
func sigV4(in signingInput) string {
	canonical, signedHeaders := in.canonicalRequest()
	signature := hex.EncodeToString(hmacSHA256(in.signingKey(), in.stringToSign(canonical)))
	return fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		in.keyID, in.scope(), signedHeaders, signature)
}

// signingKey is the derived key: the secret prefixed with "AWS4", folded through the date, region, service and
// aws4_request, in that order.
func (in signingInput) signingKey() []byte {
	key := hmacSHA256([]byte("AWS4"+in.secret), in.at.UTC().Format("20060102"))
	key = hmacSHA256(key, in.region)
	key = hmacSHA256(key, in.service)
	return hmacSHA256(key, "aws4_request")
}

func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}
