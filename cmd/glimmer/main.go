// Command glimmer is the whole service: one binary, the frontend inside it, SQLite beside it. It parses,
// chunks, queues, stores and serves. Synthesis happens on a voice box over the tailnet or at a provider,
// never in this process (PLAN.md, "The shape").
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/AutumnsGrove/glimmer/internal/doctor"
	"github.com/AutumnsGrove/glimmer/internal/fetch"
	"github.com/AutumnsGrove/glimmer/internal/human"
	"github.com/AutumnsGrove/glimmer/internal/narrate"
	"github.com/AutumnsGrove/glimmer/internal/notebook"
	"github.com/AutumnsGrove/glimmer/internal/serve"
	"github.com/AutumnsGrove/glimmer/internal/store"
	"github.com/AutumnsGrove/glimmer/internal/update"
	"github.com/AutumnsGrove/glimmer/internal/vault"
	"github.com/AutumnsGrove/glimmer/internal/version"
	"github.com/AutumnsGrove/glimmer/internal/voice"
)

// defaultAddr is loopback, not 0.0.0.0. Glimmer is a private reading library behind tailscale serve;
// the only way in is the tailnet, and the process itself listens nowhere else.
const defaultAddr = "127.0.0.1:8900"

// consumerAddr is the second loopback listener for the host bridge a container network reaches (D61). It
// accepts bearer tokens only; the tailnet listener above keeps both doors behind tailscale serve. Both
// stay loopback: the bridge owns the network-facing socket, not the app.
const consumerAddr = "127.0.0.1:8901"

// The commands. serve is the default, because a bare `glimmer` is what a systemd unit will run.
const (
	commandServe       = "serve"
	commandVersion     = "version"
	commandHealthcheck = "healthcheck"
	commandSnapshot    = "snapshot"
	commandDoctor      = "doctor"
	commandOrigin      = "origin"
	commandExport      = "export"
)

// defaultDataDir is where the database and audio live when GLIMMER_DATA_DIR says nothing. The container sets
// it to /data; a checkout gets ./data, which is the same folder the compose file mounts.
const defaultDataDir = "data"

// errChecksFailed ends the doctor command with a non-zero status without printing a second, redundant line:
// the report above the exit is the answer.
var errChecksFailed = errors.New("doctor: one or more checks failed, see the report above")

// invocation is what the arguments asked for, once they have been read.
type invocation struct {
	command string
	addr    string
	dataDir string
	// snapshotOut is the file `glimmer snapshot` writes, relative to the data directory. The update
	// watcher restores store.SnapshotName by name, so that stays the default; the nightly backup asks
	// for its own file rather than writing into the name a rollback depends on.
	snapshotOut string
	// originID and originName are `glimmer origin`'s pair: both set a document's origin, neither lists the
	// documents that have none.
	originID   string
	originName string
	// exportOut, exportPush and exportIngest are `glimmer export`'s: where the standalone files go, whether
	// to also send each note to the notebook's ingest door, and the door's base URL (default
	// GLIMMER_INGEST_URL, then http://127.0.0.1:8902).
	exportOut    string
	exportPush   bool
	exportIngest string
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "glimmer:", err)
		os.Exit(1)
	}
}

// run is main without the exit, so the command's own behaviour is testable.
func run(args []string, stdout, stderr io.Writer) error {
	inv, err := parseInvocation(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		// -h and --help printed the usage and asked not to go on. That is a success, not a failure.
		return nil
	}
	if err != nil {
		return err
	}

	switch inv.command {
	case commandVersion:
		fmt.Fprintln(stdout, version.Version)
		return nil
	case commandHealthcheck:
		// The container's HEALTHCHECK: distroless has no shell or curl, so the binary probes itself
		// (Dockerfile, docs/BUILD.md).
		return serve.Probe(context.Background(), inv.addr)
	case commandSnapshot:
		return snapshot(context.Background(), inv.dataDir, inv.snapshotOut, stdout)
	case commandDoctor:
		return runDoctor(context.Background(), inv.dataDir, stdout)
	case commandOrigin:
		return runOrigin(context.Background(), inv.dataDir, inv.originID, inv.originName, stdout)
	case commandExport:
		return runExport(context.Background(), inv, stdout)
	case commandServe:
		return serveUntilInterrupted(inv.addr, inv.dataDir, stderr)
	default:
		usage(stderr)
		return fmt.Errorf("unknown command %q", inv.command)
	}
}

// parseInvocation reads the command and its flags. The command is taken off the front before the flags
// are parsed, because flag.Parse stops at the first non-flag argument: leaving it in the list makes every
// flag after it invisible, so `glimmer serve -addr 0.0.0.0:9000` would quietly listen on the default.
// Leftover positional arguments are an error for the same reason, rather than something to ignore.
func parseInvocation(args []string, stderr io.Writer) (invocation, error) {
	inv := invocation{command: commandServe}
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		inv.command, rest = args[0], args[1:]
	}

	flags := flag.NewFlagSet("glimmer", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { usage(stderr) }
	flags.StringVar(&inv.addr, "addr", defaultAddr, "loopback address to listen on")
	defaultDir := os.Getenv("GLIMMER_DATA_DIR")
	if defaultDir == "" {
		defaultDir = defaultDataDir
	}
	flags.StringVar(&inv.dataDir, "data", defaultDir, "directory holding the database (or GLIMMER_DATA_DIR)")
	var outFlag string
	flags.StringVar(&outFlag, "out", "", "file `glimmer snapshot` writes, or directory `glimmer export` writes to")
	flags.StringVar(&inv.originID, "id", "", "document to give an origin, for `glimmer origin`")
	flags.StringVar(&inv.originName, "origin", "", "app name to set on -id, for `glimmer origin`")
	flags.BoolVar(&inv.exportPush, "push", false, "for `glimmer export`: also send each note to the notebook's ingest door")
	flags.StringVar(&inv.exportIngest, "ingest", "", "for `glimmer export -push`: the notebook's base URL (default GLIMMER_INGEST_URL or "+notebook.DefaultIngestURL+")")
	if err := flags.Parse(rest); err != nil {
		return invocation{}, err
	}
	if extra := flags.Args(); len(extra) > 0 {
		return invocation{}, fmt.Errorf("unexpected argument %q after %s", extra[0], inv.command)
	}
	outSet := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "out" {
			outSet = true
		}
	})
	switch inv.command {
	case commandSnapshot:
		if !outSet {
			outFlag = store.SnapshotName
		}
		out, err := cleanSnapshotOut(outFlag)
		if err != nil {
			return invocation{}, err
		}
		inv.snapshotOut = out
	case commandExport:
		if outSet {
			inv.exportOut = strings.TrimSpace(outFlag)
		}
		inv.exportIngest = strings.TrimSpace(inv.exportIngest)
	}
	if inv.command == commandOrigin {
		inv.originID = strings.TrimSpace(inv.originID)
		inv.originName = strings.ToLower(strings.TrimSpace(inv.originName))
		if (inv.originID == "") != (inv.originName == "") {
			return invocation{}, errors.New("origin: give both -id and -origin to set one, or neither to list documents with no origin")
		}
	}
	return inv, nil
}

// cleanSnapshotOut keeps -out inside the data directory. A backup file that landed somewhere else would
// either overwrite something the app owns or be invisible to the restore that expects it, and both are
// worse than refusing the flag.
func cleanSnapshotOut(out string) (string, error) {
	cleaned := filepath.Clean(out)
	if out == "" || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("snapshot: -out must be a path inside the data directory, got %q", out)
	}
	return cleaned, nil
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: glimmer [serve] [-addr 127.0.0.1:8900] [-data DIR]")
	fmt.Fprintln(w, "       glimmer healthcheck [-addr 127.0.0.1:8900]")
	fmt.Fprintln(w, "       glimmer snapshot [-data DIR] [-out FILE]")
	fmt.Fprintln(w, "       glimmer doctor [-data DIR]")
	fmt.Fprintln(w, "       glimmer origin [-data DIR] [-id ID -origin NAME]")
	fmt.Fprintln(w, "       glimmer export [-data DIR] [-out DIR] [-push] [-ingest URL]")
	fmt.Fprintln(w, "       glimmer version")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  serve        parse, queue, store and serve (the default)")
	fmt.Fprintln(w, "  healthcheck  ask a running Glimmer for /healthz; exit non-zero if it does not answer")
	fmt.Fprintln(w, "  snapshot     write a consistent copy of the database to data/backups/pre-update.db, or to -out")
	fmt.Fprintln(w, "  doctor       report on the data directory, the database, the disk and the config, then exit")
	fmt.Fprintln(w, "  origin       list documents with no origin, or give one an origin with -id and -origin")
	fmt.Fprintln(w, "  export       write the library as notebook markdown (-out DIR), send it to the notebook (-push)")
	fmt.Fprintln(w, "  version      print the build stamp and exit")
}

func serveUntilInterrupted(addr, dataDir string, stderr io.Writer) error {
	if err := checkLoopback(addr); err != nil {
		return err
	}
	if err := checkLoopback(consumerAddr); err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Migrations run before the listener opens, so the app never answers a request with half a schema. A
	// database that cannot be opened or migrated is a failed start, which is what the container's health check
	// reports and what makes the update watcher roll back.
	db, err := store.Open(ctx, dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	applied, known, err := db.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	logger.Info("schema ready", "path", db.Path(), "version", applied, "of", known)

	chain, err := voiceChain(environ(), logger)
	if err != nil {
		return err
	}
	if chain.Len() == 0 {
		logger.Warn("no voice box is configured, so nothing can be narrated: set GLIMMER_TTS_URL (docs/INSTALL.md)")
	}
	if chain.CanSpeakChapter(narrate.DefaultModel) {
		logger.Info("the paid fallback is in the chain, for when both voice boxes are asleep")
	}
	// The read-only view of the audio vault (D63). It is optional: without it a recording the working set has
	// evicted is the 503 it has always been, and nothing tries to reach the bucket. A half-written set of lines
	// is a warning and the fetch stays off, so a typo cannot stop the library from opening.
	var fetcher narrate.Fetcher
	vaultClient, vaultErr := vault.FromEnv(environ())
	if vaultErr != nil {
		logger.Warn("the vault fetch is off", "error", vaultErr)
	}
	if vaultClient != nil {
		logger.Info("the vault is configured: a cold recording is fetched from R2", "bucket", vaultClient.Bucket())
		fetcher = vaultClient
	}
	svc := narrate.New(narrate.Config{Store: db, Speaker: chain, Vault: fetcher, DataDir: dataDir, Logger: logger})
	// Half-written temps from a killed process go now, while nothing else can be writing: a request arriving
	// after the listeners open is also writing temps under the same trees.
	svc.SweepTemps()
	// The update handshake is the app's half of D20: a folder shared with the host watcher, empty on a
	// checkout, mounted at /update-signal in the container (D42).
	signalDir := strings.TrimSpace(os.Getenv("GLIMMER_SIGNAL_DIR"))

	// The workers stop with the server, whichever of the two ends first, and the database is not closed until
	// they have: a job writing its progress into a closed database is a lost update and a noisy log.
	workCtx, stopWork := context.WithCancel(ctx)
	workers := make(chan struct{})
	go func() {
		defer close(workers)
		_ = svc.Run(workCtx)
	}()
	api := &serve.API{
		Store: db, Narrate: svc, Voices: chain, Logger: logger, Fetch: fetch.New(),
		Signal: update.New(signalDir),
	}
	options := serve.Options{
		Version: version.Version,
		Logger:  logger,
		Tokens:  serve.TokensFromEnv(environ()),
		API:     api,
	}
	// serve.New fills the build stamp onto the API it is given, so each listener gets its own copy and the
	// two servers never write the same field while starting together.
	consumerAPI := *api
	consumerOptions := options
	consumerOptions.ConsumerOnly = true
	consumerOptions.API = &consumerAPI

	err = listenBoth(ctx, serve.Run, addr, consumerAddr, options, consumerOptions)
	stopWork()
	<-workers
	return err
}

// serveRun is one listener, so tests can drive listenBoth without opening a socket.
type serveRun func(ctx context.Context, addr string, opts serve.Options) error

// listenBoth runs the tailnet listener and the bearer-only consumer listener together. Both stop on ctx;
// if either returns an error the other is cancelled, waited for, and the first error is returned, so a
// listener that cannot bind is a failed start rather than half an app answering.
func listenBoth(ctx context.Context, run serveRun, addr, consumerAddr string, options, consumerOptions serve.Options) error {
	listenCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 2)
	go func() { errs <- run(listenCtx, addr, options) }()
	go func() { errs <- run(listenCtx, consumerAddr, consumerOptions) }()
	var firstErr error
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil && firstErr == nil {
			firstErr = err
			cancel()
		}
	}
	return firstErr
}

// voiceChain builds the chain from GLIMMER_TTS_URL, one voice box address or several separated by commas, in
// the order they are tried. An empty or unset variable is an empty chain, not an error: the library is still
// worth opening, and doctor and the log both say what is missing. A malformed address is an error, because
// it would otherwise be skipped at the moment a book is waiting on it.
func voiceChain(env map[string]string, logger *slog.Logger) (*voice.Chain, error) {
	var drivers []voice.Driver
	for _, address := range strings.Split(env["GLIMMER_TTS_URL"], ",") {
		if strings.TrimSpace(address) == "" {
			continue
		}
		box, err := voice.NewBox(address, env["GLIMMER_TTS_KEY"], &http.Client{})
		if err != nil {
			return nil, fmt.Errorf("GLIMMER_TTS_URL: %w", err)
		}
		drivers = append(drivers, box)
	}
	// The paid fallback is last and appears only when a key is configured: audio is never sent to a provider
	// that is not in the config (AGENTS.md), and an entry that cannot authenticate is not a fallback.
	if key := strings.TrimSpace(env["GLIMMER_OPENROUTER_KEY"]); key != "" {
		paid, err := voice.NewOpenRouter(key, &http.Client{})
		if err != nil {
			return nil, fmt.Errorf("GLIMMER_OPENROUTER_KEY: %w", err)
		}
		drivers = append(drivers, paid)
	}
	return voice.NewChain(drivers, voice.Options{Logger: logger, StartGrace: voice.DefaultStartGrace}), nil
}

// snapshot is the subcommand the update watcher calls before it replaces the image. It writes
// data/backups/pre-update.db and prints the size, so the watcher's log and the operator's eye agree.
func snapshot(ctx context.Context, dataDir, out string, stdout io.Writer) error {
	db, err := store.Open(ctx, dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	path := filepath.Join(dataDir, out)
	size, err := db.Snapshot(ctx, path)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "snapshot: %s written to %s\n", human.Bytes(size), path)
	return nil
}

// runOrigin is the operator's way to give old documents an origin (D62, the ones Harbor sent before the field
// existed). With no flags it lists the documents that have none, newest first, as id, title and when they were
// added, so her eye picks the id; with -id and -origin it sets one by hand.
func runOrigin(ctx context.Context, dataDir, id, origin string, stdout io.Writer) error {
	db, err := store.Open(ctx, dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if id != "" {
		if setErr := db.SetOrigin(ctx, id, origin); setErr != nil {
			if errors.Is(setErr, store.ErrNotFound) {
				return fmt.Errorf("origin: no document has id %s", id)
			}
			return setErr
		}
		fmt.Fprintf(stdout, "origin: %s is %s\n", id, strings.ToLower(strings.TrimSpace(origin)))
		return nil
	}

	docs, err := db.DocumentsWithoutOrigin(ctx)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		fmt.Fprintln(stdout, "origin: every document has one")
		return nil
	}
	for _, d := range docs {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", d.ID, d.Title, store.Stamp(d.CreatedAt))
	}
	return nil
}

// runDoctor reports on the installation and exits non-zero if anything failed. It never repairs: the fix is
// printed in the check's detail.
func runDoctor(ctx context.Context, dataDir string, stdout io.Writer) error {
	checks, err := doctor.Run(ctx, doctor.Options{
		Version: version.Version,
		DataDir: dataDir,
		Env:     environ(),
	})
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, doctor.Report(version.Version, dataDir, checks))
	if doctor.Failed(checks) {
		return errChecksFailed
	}
	return nil
}

func environ() map[string]string {
	env := make(map[string]string, len(os.Environ()))
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	return env
}

// checkLoopback refuses to listen on anything a network can reach. A typo that turns 127.0.0.1 into
// 0.0.0.0 would put an unauthenticated private library on whatever wifi the box is joined to, so the
// invariant is enforced at the process boundary rather than trusted to the install instructions.
func checkLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("address %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	// SplitHostPort strips the brackets from an IPv6 literal such as [::1]:8900.
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("address %q is not loopback: Glimmer listens on 127.0.0.1 only", addr)
	}
	return nil
}
