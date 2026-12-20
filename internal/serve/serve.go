// Package serve is the one HTTP surface: the read-along player, the /api/v1 endpoints, and /healthz.
//
// It is deliberately the only net/http server in the binary. Every other package takes data and returns
// data or an error; nothing else opens a socket. That keeps the listener, the identity lock and the
// static handler in one place, where they can be read in one sitting.
package serve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/AutumnsGrove/glimmer/web"
)

// manifestType is the media type a web app manifest is served as. Go's mime table has no entry for
// .webmanifest on macOS or in the distroless image, so a manifest would be sniffed as text/plain, and
// Chrome refuses a manifest that is not a JSON type: the app would install without its icons, or not at
// all. Set on the response rather than registered process-wide, so nothing global is mutated (STANDARDS 1).
const manifestType = "application/manifest+json"

// indexDocument is the single fallback document the SvelteKit build produces, because the app routes on
// the client (web/src/routes/+layout.ts). Every unknown path gets it instead of a 404.
const indexDocument = "index.html"

// shutdownGrace bounds how long a cancelled process waits for connections to finish. A chapter being
// streamed to a phone is not worth keeping the box awake for, and the player resumes from its position.
const shutdownGrace = 5 * time.Second

// Options is what the server cannot know by itself.
type Options struct {
	// Version is the build stamp /healthz reports.
	Version string

	// Static is the built frontend. Nil means the copy embedded in the binary, which is what the box
	// runs. A test passes an in-memory tree so it does not need a SvelteKit build to exercise routing.
	Static fs.FS

	// Logger takes the listen line and the server's own errors. Nil discards both.
	Logger *slog.Logger

	// API is the library behind /api/v1 and /audio. Nil serves only the player and /healthz, which is what the
	// routing tests want and what a build with no database would be.
	API *API

	// Tokens are the service-consumer bearer tokens, keyed by consumer name (GLIMMER_TOKEN_<CONSUMER>,
	// lowercased). They are hashed before the handler keeps them and are never logged or printed.
	Tokens map[string]string

	// ConsumerOnly is the bearer-only listener a host bridge forwards from a container network (D61).
	// It refuses the Tailscale header outright rather than trusting it the way the tailnet listener does.
	ConsumerOnly bool
}

// New returns the handler. It is a plain http.Handler, so tests drive it without a listener and the
// server wrapper stays three lines long.
func New(opts Options) http.Handler {
	build := opts.Static
	if build == nil {
		build = web.Build()
	}
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", Healthz(opts.Version))
	if opts.API != nil {
		opts.API.Version = opts.Version
		opts.API.register(mux)
	}
	mux.Handle("/", spa(build))
	if consumers := ConsumerNames(opts.Tokens); len(consumers) > 0 && opts.Logger != nil && !opts.ConsumerOnly {
		// Names only, never a value: the log is a file on a box, not a secrets store.
		opts.Logger.Info("service consumers can reach the library with bearer tokens", "consumers", consumers)
	}
	// Wrapped last and as a whole: everything registered above is behind the lock unless healthPath says
	// otherwise, including the player itself.
	return requireIdentity(gzipJSON(mux), newTokenSet(opts.Tokens), opts.Logger, opts.ConsumerOnly)
}

// Run listens on addr until ctx is cancelled, then shuts down with a bounded grace period. It returns
// the listener's error if the address is taken or refused, so the command can report it and exit.
func Run(ctx context.Context, addr string, opts Options) error {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           New(opts),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		// No WriteTimeout on purpose: a chapter is streamed with range requests, and a slow phone on the
		// tailnet is a slow connection, not a fault. /healthz does not wait on anything, so a stalled
		// client cannot make the process look unhealthy.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	errs := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", addr, "version", opts.Version)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		// WithoutCancel: the shutdown deadline must outlive the cancellation that triggered it.
		grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
		defer cancel()
		return server.Shutdown(grace)
	}
}

// immutablePrefix is the only part of the build that may be cached forever: SvelteKit names those files by
// a hash of their content, so a name can never mean two different bytes. It is matched against the resolved
// file name, never the requested path, because a miss under it falls back to the shell.
const immutablePrefix = "_app/immutable/"

// spa serves the embedded build, with the client-side fallback. The path is cleaned against "/" before
// it reaches the filesystem, so a request for "/../etc/passwd" is a miss that gets the fallback document
// rather than a file outside the build.
func spa(build fs.FS) http.Handler {
	// No index document means no app. A fresh clone has only web/build/.gitkeep, and the honest answer is
	// a 404 that says what to run, not a 200 with a directory listing of the embed.
	if _, err := fs.Stat(build, indexDocument); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "the frontend has not been built yet (run make web)", http.StatusNotFound)
		})
	}

	// The shell's ETag is its content, computed once. Without one, and without a Cache-Control, a browser
	// has nothing to revalidate against and may paint a build from days ago; an installed web app most of
	// all, since nothing on the page ever asks it to look again.
	etag := shellETag(build)

	files := http.FileServerFS(build)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = indexDocument
		}
		if info, err := fs.Stat(build, name); err != nil || info.IsDir() {
			name = indexDocument
		}
		// http.FileServerFS keeps a Content-Type that is already set.
		if strings.HasSuffix(name, ".webmanifest") {
			w.Header().Set("Content-Type", manifestType)
		}

		// Hashed assets may be kept forever; everything else, the shell included, must be revalidated. The
		// decision is made from the file that will be served, not from the request: a missing asset under
		// the immutable prefix falls back to the shell above, and a shell handed a one-year immutable cache
		// at an asset URL would stay on the browser past any rollback. The ETag is only the shell's, so a
		// conditional request for the favicon cannot be answered 304 with the shell's identity.
		if name != indexDocument && strings.HasPrefix(name, immutablePrefix) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
			if name == indexDocument && etag != "" {
				w.Header().Set("ETag", etag)
			}
		}

		// FileServerFS redirects "/index.html" to "./", so the fallback is requested as the root
		// directory and the file server serves the index document itself. Asking for the file by name
		// would be a redirect loop.
		target := "/"
		if name != indexDocument {
			target = "/" + name
		}
		clone := r.Clone(r.Context())
		clone.URL.Path = target
		files.ServeHTTP(w, clone)
	})
}

// shellETag is the ambiguous-quoted hash of the shell document, which is what an If-None-Match compares
// against. Empty when the document cannot be read, since a wrong ETag is worse than no validator.
func shellETag(build fs.FS) string {
	body, err := fs.ReadFile(build, indexDocument)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}
