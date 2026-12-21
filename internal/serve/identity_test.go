package serve

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testLogin    = "autumn@example.com"
	testConsumer = "harbor"
	// Not shaped like a real credential on purpose (AGENTS.md): a test token is a fixture, not a secret.
	testToken = "harbor-test-token-not-a-secret"
)

// getAs sends a GET the way `tailscale serve` would, with the login it vouches for.
func getAs(t *testing.T, handler http.Handler, path, login string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	if login != "" {
		req.Header.Set(identityHeader, login)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// getWithBearer sends a GET with the service-consumer door's header, verbatim.
func getWithBearer(t *testing.T, handler http.Handler, path, authorization string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Header.Set("Authorization", authorization)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestEveryRouteButHealthzRefusesAnAnonymousCaller(t *testing.T) {
	handler := New(Options{Version: testStamp, Static: testBuild()})

	// The player, an asset, an API path that does not exist yet and one that never will: the lock sits in
	// front of the mux, so what is registered behind it does not matter.
	for _, path := range []string{"/", "/library/the-iliad", "/_app/immutable/app.js", "/api/v1/documents", "/audio/x", "/nope"} {
		rec := getAs(t, handler, path, "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s with no login = %d, want 401", path, rec.Code)
		}
	}
}

func TestHealthzNeedsNoLogin(t *testing.T) {
	rec := getAs(t, New(Options{Version: testStamp, Static: testBuild()}), "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz with no login = %d, want 200", rec.Code)
	}
}

func TestABlankLoginIsNoLogin(t *testing.T) {
	// A proxy that sets the header empty has vouched for nobody.
	rec := getAs(t, New(Options{Version: testStamp, Static: testBuild()}), "/", "   ")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET / with a blank login = %d, want 401", rec.Code)
	}
}

func TestALoginReachesThePlayerAndTheHandler(t *testing.T) {
	var seen, seenConsumer string
	handler := requireIdentity(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, seenConsumer = Identity(r.Context()), Consumer(r.Context())
	}), nil, nil, false)

	rec := getAs(t, handler, "/anything", testLogin)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if seen != testLogin {
		t.Errorf("Identity(ctx) = %q, want %q", seen, testLogin)
	}
	if seenConsumer != "" {
		t.Errorf("Consumer(ctx) = %q on the browser door, want empty", seenConsumer)
	}
	if got := Identity(t.Context()); got != "" {
		t.Errorf("Identity on a bare context = %q, want empty", got)
	}
	if got := Consumer(t.Context()); got != "" {
		t.Errorf("Consumer on a bare context = %q, want empty", got)
	}
}

func TestABearerTokenReachesTheHandlerAsTheConsumerName(t *testing.T) {
	// The name from GLIMMER_TOKEN_HARBOR is lowercased, whatever the environment wrote; the handler is told
	// the consumer's name, never the token.
	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		var seen, seenConsumer string
		handler := requireIdentity(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen, seenConsumer = Identity(r.Context()), Consumer(r.Context())
		}), newTokenSet(map[string]string{"HARBOR": testToken}), nil, false)

		rec := getWithBearer(t, handler, "/api/v1/documents", scheme+" "+testToken)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200 (%s)", scheme, rec.Code, rec.Body.String())
		}
		if seen != testConsumer {
			t.Errorf("%s: Identity(ctx) = %q, want %q", scheme, seen, testConsumer)
		}
		if seenConsumer != testConsumer {
			t.Errorf("%s: Consumer(ctx) = %q, want %q", scheme, seenConsumer, testConsumer)
		}
	}
}

func TestTheConsumerListenerRefusesTheBrowserHeader(t *testing.T) {
	handler := New(Options{
		Version: testStamp, Static: testBuild(), ConsumerOnly: true,
		Tokens: map[string]string{testConsumer: testToken},
	})

	// On the listener a host bridge forwards from a container network, a Tailscale login is just a
	// string a container sent. Only the bearer door opens it.
	rec := getAs(t, handler, "/api/v1/documents", testLogin)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET with a Tailscale header on the consumer listener = %d, want 401", rec.Code)
	}
	if strings.Contains(rec.Body.String(), testToken) {
		t.Error("the refusal repeated the token")
	}
	if !strings.Contains(rec.Body.String(), "Bearer") {
		t.Errorf("refusal = %q, want it to name the bearer door", rec.Body.String())
	}

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"bearer alone":        getWithBearer(t, handler, "/api/v1/documents", "Bearer "+testToken),
		"bearer with a login": getWithBearer(t, handler, "/api/v1/documents", "Bearer "+testToken, identityHeader, testLogin),
	} {
		if rec.Code == http.StatusUnauthorized {
			t.Errorf("%s: status = 401, want the bearer to open the consumer listener", name)
		}
	}
	if rec := getAs(t, handler, "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz on the consumer listener = %d, want 200", rec.Code)
	}
}

func TestABearerTokenOpensTheWholeSurfaceButHealthzNeedsNone(t *testing.T) {
	handler := New(Options{Version: testStamp, Static: testBuild(), Tokens: map[string]string{testConsumer: testToken}})

	for _, path := range []string{"/", "/api/v1/documents", "/audio/assembly/" + strings.Repeat("a", 64), "/nope"} {
		rec := getWithBearer(t, handler, path, "Bearer "+testToken)
		if rec.Code == http.StatusUnauthorized {
			t.Errorf("GET %s with a valid bearer = %d, want anything but 401", path, rec.Code)
		}
	}
	// /healthz stays exempt from both doors.
	if rec := getWithBearer(t, handler, "/healthz", "Bearer "+testToken); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz with a bearer = %d, want 200", rec.Code)
	}
	if rec := getAs(t, handler, "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz with no header = %d, want 200", rec.Code)
	}
}

func TestABadBearerTokenIsRefusedWithoutRepeatingIt(t *testing.T) {
	const wrong = "harbor-wrong-token-not-a-secret"
	handler := New(Options{Version: testStamp, Static: testBuild(), Tokens: map[string]string{testConsumer: testToken}})

	for name, header := range map[string]string{
		"an unknown token":   "Bearer " + wrong,
		"a bare scheme":      "Bearer",
		"an empty token":     "Bearer    ",
		"the wrong scheme":   "Basic " + testToken,
		"no scheme at all":   testToken,
		"extra fields":       "Bearer " + testToken + " again",
		"a token with space": "Bearer " + testToken + " x",
	} {
		rec := getWithBearer(t, handler, "/api/v1/documents", header)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", name, rec.Code)
			continue
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", name, got)
		}
		body := rec.Body.String()
		for _, secret := range []string{wrong, testToken} {
			if strings.Contains(body, secret) {
				t.Errorf("%s: the refusal repeated a token: %q", name, body)
			}
		}
		if !strings.Contains(body, "private library") {
			t.Errorf("%s: refusal = %q, want it to say this is a private library", name, body)
		}
	}
}

func TestABrokenBearerDoesNotFallBackToTheBrowserDoor(t *testing.T) {
	// Both headers on one request is a misconfigured consumer. Answering it as the Tailscale login would hide
	// the broken token until someone depended on the consumer's own identity.
	handler := New(Options{Version: testStamp, Static: testBuild(), Tokens: map[string]string{testConsumer: testToken}})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/documents", nil)
	req.Header.Set(identityHeader, testLogin)
	req.Header.Set("Authorization", "Bearer definitely-not-the-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestARevokedOrBlankTokenIsNoLongerAccepted(t *testing.T) {
	// Revoking is blanking the line in .env and recreating the container. The next handler has no token for
	// the consumer, so the old value opens nothing.
	handler := New(Options{
		Version: testStamp, Static: testBuild(),
		Tokens: map[string]string{testConsumer: "   ", "other": ""},
	})
	if rec := getWithBearer(t, handler, "/api/v1/documents", "Bearer "+testToken); rec.Code != http.StatusUnauthorized {
		t.Errorf("a blank configured token still opened the library: status = %d", rec.Code)
	}
	if rec := getWithBearer(t, handler, "/api/v1/documents", "Bearer    "); rec.Code != http.StatusUnauthorized {
		t.Errorf("an empty bearer still opened the library: status = %d", rec.Code)
	}
}

func TestTokensFromEnvFindsOnlyTheConsumerNames(t *testing.T) {
	env := map[string]string{
		"GLIMMER_TOKEN_HARBOR": "one",
		"GLIMMER_TOKEN_NOTES":  "two",
		"GLIMMER_TOKEN_BLANK":  "   ",
		"GLIMMER_TOKEN_":       "nameless",
		"GLIMMER_TTS_KEY":      "not a consumer",
		"GLIMMER_SIGNAL_DIR":   "/update-signal",
	}
	tokens := TokensFromEnv(env)
	if len(tokens) != 3 {
		t.Fatalf("tokens = %v, want harbor, notes and blank", tokens)
	}
	if tokens["harbor"] != "one" || tokens["notes"] != "two" || tokens["blank"] != "   " {
		t.Errorf("tokens = %v, want the values from the environment", tokens)
	}
	if _, ok := tokens["tts_key"]; ok {
		t.Error("a variable that is not GLIMMER_TOKEN_ was read as a consumer token")
	}
	names := ConsumerNames(tokens)
	if got := strings.Join(names, ","); got != "harbor,notes" {
		t.Errorf("ConsumerNames = %q, want harbor,notes (blank values are not consumers)", got)
	}
}

func TestNoTokenReachesTheLogs(t *testing.T) {
	const wrong = "harbor-wrong-token-not-a-secret"
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// A handler that records the identity on every request, the way the API records actions.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.Info("action", "login", Identity(r.Context()))
	})
	handler := requireIdentity(inner, newTokenSet(map[string]string{testConsumer: testToken}), logger, false)

	rec := getWithBearer(t, handler, "/api/v1/documents", "Bearer "+wrong)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	rec = getWithBearer(t, handler, "/api/v1/documents", "Bearer "+testToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	text := logged.String()
	for _, secret := range []string{testToken, wrong} {
		if strings.Contains(text, secret) {
			t.Errorf("a token appeared in the log: %q", text)
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("a token appeared in the response: %q", rec.Body.String())
		}
	}
	if !strings.Contains(text, "login="+testConsumer) {
		t.Errorf("the log did not name the consumer: %q", text)
	}
	if !strings.Contains(text, "bearer token refused") {
		t.Errorf("the refusal was not logged: %q", text)
	}
}

func TestBearerAuthStreamsRangeAudio(t *testing.T) {
	w := newWorld(t)
	id := w.paste(t, sampleText)["id"].(string)
	w.narrateAndWait(t, id, `{}`)
	tl := decodeBody[struct {
		Audio string `json:"audio"`
	}](t, w.do(t, http.MethodGet, "/api/v1/documents/"+id+"/timeline", ""))
	if tl.Audio == "" {
		t.Fatal("the timeline had no audio path")
	}

	// The same stack behind the consumer door, with no Tailscale header anywhere: Harbor's case.
	handler := New(Options{Version: testStamp, Static: testBuild(), API: w.api, Tokens: map[string]string{testConsumer: testToken}})
	get := func(path string, header ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	full := get(tl.Audio)
	if full.Code != http.StatusOK {
		t.Fatalf("GET %s with a bearer = %d, want 200 (%s)", tl.Audio, full.Code, full.Body.String())
	}
	if got := full.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges = %q, want bytes", got)
	}

	const whole = "[The curb was wet.][The bus was already pulling away.][She ran anyway.]"
	part := get(tl.Audio, "Range", "bytes=19-30")
	if part.Code != http.StatusPartialContent {
		t.Fatalf("range GET with a bearer = %d, want 206 (%s)", part.Code, part.Body.String())
	}
	if part.Body.String() != whole[19:31] {
		t.Errorf("range = %q, want %q", part.Body.String(), whole[19:31])
	}

	// Without the header the same range is refused; the door is still a door.
	anon := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tl.Audio, nil)
	req.Header.Set("Range", "bytes=19-30")
	handler.ServeHTTP(anon, req)
	if anon.Code != http.StatusUnauthorized {
		t.Errorf("range GET without a bearer = %d, want 401", anon.Code)
	}
}

// Identity on a cancelled context still answers what the middleware put there; this guards against a
// middleware change that reads the value from the wrong context.
func TestIdentityReadsTheRequestContext(t *testing.T) {
	ctx := context.WithValue(t.Context(), identityKey{}, testConsumer)
	if got := Identity(ctx); got != testConsumer {
		t.Errorf("Identity = %q, want %q", got, testConsumer)
	}
}
