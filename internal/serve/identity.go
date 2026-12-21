package serve

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"slices"
	"strings"
)

// identityHeader is what `tailscale serve` sets on a request that arrived over the tailnet. The process
// listens on loopback only, so the proxy is the only thing that can put a request in front of it, and the
// proxy overwrites this header rather than forwarding one a client sent. Something running on the same box
// could set it by hand, which is why the listener refusing every non-loopback address matters as much as
// this check does.
const identityHeader = "Tailscale-User-Login"

// tokenPrefix names the per-consumer bearer tokens. GLIMMER_TOKEN_HARBOR is the consumer "harbor"; the
// suffix is the name that appears in the logs and never the value (PLAN.md, "Two doors, both explicit").
const tokenPrefix = "GLIMMER_TOKEN_"

// healthPath is the one route the lock lets through. A probe that needed an identity would be a probe that
// could not tell a dead process from a missing header, and the container's own health check has none to send.
const healthPath = "/healthz"

type identityKey struct{}

type consumerKey struct{}

// Identity is who the handler is answering: the login the proxy vouched for, or the name of the service
// consumer whose bearer token matched. It is empty only on /healthz, which is exempt, so a handler behind
// the lock can rely on it. It is always a name, never a secret.
func Identity(ctx context.Context) string {
	login, _ := ctx.Value(identityKey{}).(string)
	return login
}

// Consumer is the service consumer whose bearer token opened the door, and empty on the browser door. Identity
// answers who is asking; Consumer answers which app sent the document, which is what a document's origin is
// (D62). A Tailscale login is a person, not an app, so it is never an origin.
func Consumer(ctx context.Context) string {
	name, _ := ctx.Value(consumerKey{}).(string)
	return name
}

// bearer is one configured service consumer. Only the hash of the token is kept after the handler is built,
// so a process that is asked to print its configuration or dump its memory does not hold the secret.
type bearer struct {
	name string
	hash [sha256.Size]byte
}

// tokenSet is the configured bearer tokens, hashed once. A blank value is not a token: an empty line in
// .env is a variable someone created and left unfilled, not a key that opens the library.
type tokenSet []bearer

// newTokenSet hashes the consumer tokens (name to token). It is the only place the plaintext values are
// read, and they are not retained.
func newTokenSet(tokens map[string]string) tokenSet {
	set := make(tokenSet, 0, len(tokens))
	for raw, token := range tokens {
		name := strings.ToLower(strings.TrimSpace(raw))
		token = strings.TrimSpace(token)
		if name == "" || token == "" {
			continue
		}
		set = append(set, bearer{name: name, hash: sha256.Sum256([]byte(token))})
	}
	return set
}

// TokensFromEnv collects the per-consumer bearer tokens named GLIMMER_TOKEN_<CONSUMER>. The suffix,
// lowercased, is the consumer's name in the logs.
func TokensFromEnv(env map[string]string) map[string]string {
	tokens := make(map[string]string)
	for key, value := range env {
		consumer, ok := strings.CutPrefix(key, tokenPrefix)
		if !ok {
			continue
		}
		consumer = strings.ToLower(strings.TrimSpace(consumer))
		if consumer == "" {
			continue
		}
		tokens[consumer] = value
	}
	return tokens
}

// ConsumerNames lists the consumers a token set was built for, sorted, so the startup log can say which
// services can reach the library without ever printing a token.
func ConsumerNames(tokens map[string]string) []string {
	names := make([]string, 0, len(tokens))
	for name, token := range tokens {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" && strings.TrimSpace(token) != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// authenticate answers which consumer sent the Authorization header, if any is entitled to. The scheme is
// case-insensitive and the token must be exactly one field. Every configured hash is compared with a
// constant-time compare, so the answer's speed does not say how much of the token was right.
func (t tokenSet) authenticate(header string) (string, bool) {
	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}
	sum := sha256.Sum256([]byte(fields[1]))
	match := ""
	matched := false
	for _, b := range t {
		if subtle.ConstantTimeCompare(sum[:], b.hash[:]) == 1 {
			match = b.name
			matched = true
		}
	}
	return match, matched
}

// requireIdentity is the lock on everything except /healthz. Two doors, both explicit (PLAN.md): the player
// arrives with the Tailscale login the proxy sets, and a service consumer arrives with Authorization: Bearer
// and a token of its own. Either way the handler sees a name and never a credential, and a request with an
// Authorization header is judged by that header alone: a broken token is refused rather than quietly falling
// back to the browser door. The lock wraps the whole mux rather than each route, so a route added next month
// is locked by default and the exemption is the thing that has to be argued for. This is a private reading
// library (AGENTS.md).
//
// consumerOnly is the second loopback listener a host bridge forwards from a container network (D61). It
// refuses the Tailscale header outright: the browser door trusts that header because only tailscale serve
// can reach 127.0.0.1:8900, and a container must not be able to forge it through the bridge. Only the
// bearer door opens there.
func requireIdentity(next http.Handler, tokens tokenSet, logger *slog.Logger, consumerOnly bool) http.Handler {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			next.ServeHTTP(w, r)
			return
		}
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
			name, ok := tokens.authenticate(auth)
			if !ok {
				// The header is a credential; the log says that a bearer was refused and why, never what it was.
				logger.Warn("bearer token refused", "path", r.URL.Path, "reason", bearerReason(auth))
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, bearerMessage(auth), http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), identityKey{}, name)
			ctx = context.WithValue(ctx, consumerKey{}, name)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if consumerOnly {
			// The Tailscale header is a fact only on the tailnet listener; here it is just a string a
			// container sent. Refuse it and name the door that does open here.
			logger.Warn("tailscale identity refused on the consumer listener", "path", r.URL.Path)
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, bearerMessage(""), http.StatusUnauthorized)
			return
		}
		login := strings.TrimSpace(r.Header.Get(identityHeader))
		if login == "" {
			// The header is a fact about the connection, not a credential a person types, so there is nothing
			// to retry with. Say where the page lives instead of leaving a bare 401.
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "this is a private library: open it through the tailnet address, not the box's own port", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, login)))
	})
}

// bearerReason names the way a bearer header was refused, for the log, without repeating any of its value.
func bearerReason(header string) string {
	if fields := strings.Fields(header); len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "not a Bearer header"
	}
	return "unknown token"
}

// bearerMessage is the refusal a service consumer is told, and the only place a token is mentioned. It says
// what to send and nothing about what arrived.
func bearerMessage(header string) string {
	if fields := strings.Fields(header); len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "this is a private library: send a service token as Authorization: Bearer <token>"
	}
	return "this is a private library: that bearer token is not accepted"
}
