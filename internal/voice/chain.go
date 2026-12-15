package voice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// The breaker's numbers are the plan's (PLAN.md, "The chain"): a 500 ms probe, three failures in a row, five
// minutes off. A sleeping laptop then costs one timeout, not one per chunk.
const (
	DefaultProbeTimeout = 500 * time.Millisecond
	DefaultSpeakTimeout = 90 * time.Second
	// DefaultChapterSpeakTimeout is the same bound for a chapter-sized request. Ninety seconds is a chunk's
	// budget; a chapter can be fifteen thousand characters of audio, minutes of synthesis at the provider's
	// own rate, and cutting that off after the request has been sent is a charge with nothing to show for it.
	DefaultChapterSpeakTimeout = 10 * time.Minute
	DefaultThreshold           = 3
	DefaultCooldown            = 5 * time.Minute
	// DefaultStartGrace is how long after the process starts a probe that cannot connect is not yet a failure.
	// A container's first requests can fail while its networking comes up, and nothing is wrong with the box or
	// the provider (#57). The server asks for it; the zero Options has none, so a test sees the plain breaker.
	DefaultStartGrace = 30 * time.Second
	// DefaultStartRetry is the pause between passes over the chain while the grace lasts.
	DefaultStartRetry = 2 * time.Second

	// trustedFor is how long a success vouches for an entry. A run of two hundred sentences should not probe
	// two hundred times; the render itself is the better health check, and it is already being made.
	trustedFor = 30 * time.Second
)

// Options are the chain's knobs. The zero value is the plan's numbers and the real clock, so only a test
// sets any of them.
type Options struct {
	ProbeTimeout        time.Duration
	SpeakTimeout        time.Duration
	ChapterSpeakTimeout time.Duration
	Threshold           int
	Cooldown            time.Duration
	// StartGrace is a window after NewChain in which a probe that fails is not counted against its entry's
	// breaker, and a pass over the chain that found nobody is retried after StartRetry instead of being
	// reported. Zero, the default here, is no grace. Only probes are forgiven: a render that failed was sent
	// somewhere, and counts like any other (#57).
	StartGrace time.Duration
	StartRetry time.Duration
	Now        func() time.Time
	// Sleep waits for d or until ctx ends, and returns the context's error in that case. Only the grace retry
	// waits, so only a test of it sets this.
	Sleep  func(ctx context.Context, d time.Duration) error
	Logger *slog.Logger
}

// Chain tries its drivers in order and short-circuits on the first that answers. Falling through is explicit
// and logged with the reason, never silent, because a later entry may cost money (docs/STANDARDS.md §3).
type Chain struct {
	entries []*entry
	opts    Options
	started time.Time
}

// entry is a driver and its breaker. The mutex guards the counters only; it is never held across a call.
type entry struct {
	driver Driver

	mu        sync.Mutex
	failures  int
	openUntil time.Time
	okUntil   time.Time
	lastError string
}

// NewChain returns a chain over drivers, in the order they should be tried.
func NewChain(drivers []Driver, opts Options) *Chain {
	if opts.ProbeTimeout <= 0 {
		opts.ProbeTimeout = DefaultProbeTimeout
	}
	if opts.SpeakTimeout <= 0 {
		opts.SpeakTimeout = DefaultSpeakTimeout
	}
	if opts.ChapterSpeakTimeout <= 0 {
		opts.ChapterSpeakTimeout = DefaultChapterSpeakTimeout
	}
	if opts.Threshold <= 0 {
		opts.Threshold = DefaultThreshold
	}
	if opts.Cooldown <= 0 {
		opts.Cooldown = DefaultCooldown
	}
	if opts.StartRetry <= 0 {
		opts.StartRetry = DefaultStartRetry
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Sleep == nil {
		opts.Sleep = sleepFor
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	c := &Chain{opts: opts, started: opts.Now()}
	for _, d := range drivers {
		c.entries = append(c.entries, &entry{driver: d})
	}
	return c
}

// Len is how many entries are configured, whatever state their breakers are in.
func (c *Chain) Len() int { return len(c.entries) }

// Serves reports whether any entry offers the model, so the API can refuse a narration that no entry could
// ever answer instead of queueing it to fail.
func (c *Chain) Serves(model string) bool {
	for _, e := range c.entries {
		if e.driver.Model() == model {
			return true
		}
	}
	return false
}

// Models lists the distinct models the chain can serve, in chain order.
func (c *Chain) Models() []string {
	var out []string
	for _, e := range c.entries {
		m := e.driver.Model()
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// ErrNoVoice is returned when every entry was skipped, refused or failed. The message carries each one's
// reason, which is what an operator needs at 2 a.m.
var ErrNoVoice = errors.New("no voice box answered")

// Speak renders req as a sentence on the first voice box that will. A chapter-granularity entry is skipped:
// its audio cannot be appended to a chapter built from segments (D15), so it is asked for the whole chapter
// and never for a chunk. A cancelled context ends it at once and is nobody's fault, so it never counts
// against a breaker. A rejected request ends it too, without trying anything further.
func (c *Chain) Speak(ctx context.Context, req Request) (Result, error) {
	return c.speak(ctx, req, GranularitySentence)
}

// SpeakChapter renders req as a whole chapter on the first chapter-granularity entry that will: the paid
// fallback, used only when no box answered a sentence. Its own breaker and probe apply, so a provider that is
// down costs one timeout and a cooldown, not one timeout per chapter.
func (c *Chain) SpeakChapter(ctx context.Context, req Request) (Result, error) {
	return c.speak(ctx, req, GranularityChapter)
}

// CanSpeakChapter reports whether any entry could ever speak a whole chapter in this model, so the pipeline
// can choose the chapter path before rendering the first sentence rather than after it fails.
func (c *Chain) CanSpeakChapter(model string) bool {
	for _, e := range c.entries {
		if e.driver.Model() == model && e.driver.Capability().IsChapter() {
			return true
		}
	}
	return false
}

// sleepFor waits for d, or until ctx ends, whichever is first.
func sleepFor(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// inGrace reports whether the process is still inside its start-up window.
func (c *Chain) inGrace() bool {
	return c.opts.StartGrace > 0 && c.opts.Now().Sub(c.started) < c.opts.StartGrace
}

// probeTimeout is how long one entry's probe may take: its own deadline when it asks for one (Prober),
// otherwise the chain's tailnet default.
func (c *Chain) probeTimeout(d Driver) time.Duration {
	if p, ok := d.(Prober); ok {
		if t := p.ProbeTimeout(); t > 0 {
			return t
		}
	}
	return c.opts.ProbeTimeout
}

// speak runs passes over the chain. Inside the start-up grace a pass that found nobody only because probes
// could not connect is repeated after a short wait, so a container whose network is not up yet delays the run
// instead of failing it, and the job's attempt counter never sees a failure that was nobody's (#57). Past the
// grace the first pass is the only one, exactly as before.
func (c *Chain) speak(ctx context.Context, req Request, granularity string) (Result, error) {
	for {
		res, retry, err := c.pass(ctx, req, granularity)
		if err == nil || !retry || !c.inGrace() || !errors.Is(err, ErrNoVoice) {
			return res, err
		}
		if sleepErr := c.opts.Sleep(ctx, c.opts.StartRetry); sleepErr != nil {
			return Result{}, sleepErr
		}
	}
}

// pass tries each entry once, in order. retry says that the pass found nobody only because probes failed inside
// the grace and were not counted: at least one was forgiven, and nothing was counted against any entry. A pass
// in which a render also failed is not retried, because a retry would send that render again and could open the
// breaker from inside one call, so it returns with its real reasons on the first try.
func (c *Chain) pass(ctx context.Context, req Request, granularity string) (res Result, retry bool, err error) {
	var reasons []string
	var forgiven, counted bool
	for _, e := range c.entries {
		name := e.driver.Name()
		if e.driver.Model() != req.Model {
			continue
		}
		if e.driver.Capability().IsChapter() != (granularity == GranularityChapter) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Result{}, forgiven && !counted, err
		}
		if until, open := e.open(c.opts.Now()); open {
			reasons = append(reasons, fmt.Sprintf("%s: skipped, breaker open until %s", name, until.Format("15:04:05")))
			continue
		}

		if !e.trusted(c.opts.Now()) {
			probeCtx, cancel := context.WithTimeout(ctx, c.probeTimeout(e.driver))
			err := e.driver.Probe(probeCtx)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return Result{}, forgiven && !counted, ctx.Err()
				}
				if c.inGrace() {
					// Nothing was sent and nothing was billed, and the process has only just started: the
					// network may not be up. Say so, and leave the breaker alone (#57).
					forgiven = true
					c.opts.Logger.Info("voice entry did not answer its probe during start-up, not counted",
						"entry", name, "error", err)
				} else {
					counted = true
					c.fail(e, "probe", err)
				}
				reasons = append(reasons, name+": "+err.Error())
				continue
			}
		}

		speakCtx, cancel := context.WithTimeout(ctx, c.speakTimeout(granularity))
		res, err := e.driver.Speak(speakCtx, req)
		cancel()
		switch {
		case err == nil:
			e.succeed(c.opts.Now().Add(trustedFor))
			// Price the answer once, here, from the entry that gave it: a box is free and says so with a zero rate.
			// A driver with its own bill to report may set the cost itself, and is left alone if it did (D36).
			if res.CostMicros == 0 {
				res.CostMicros = e.driver.Capability().CostMicros(res.DurationMS)
			}
			return res, forgiven && !counted, nil
		case ctx.Err() != nil:
			return Result{}, forgiven && !counted, ctx.Err()
		case errors.Is(err, ErrUnavailable):
			// The entry answered and is healthy; it just does not have this voice cached. Another box or the
			// paid entry may have it, so say why and move on (D54).
			e.succeed(c.opts.Now().Add(trustedFor))
			reasons = append(reasons, name+": "+err.Error())
		case errors.Is(err, ErrRejected):
			// The request is the problem. The entry answered, so it is healthy.
			e.succeed(c.opts.Now().Add(trustedFor))
			return Result{}, forgiven && !counted, err
		default:
			counted = true
			c.fail(e, "speak", err)
			reasons = append(reasons, name+": "+err.Error())
		}
	}

	if len(reasons) == 0 {
		return Result{}, forgiven && !counted, fmt.Errorf("%w: no entry serves model %q", ErrNoVoice, req.Model)
	}
	return Result{}, forgiven && !counted, fmt.Errorf("%w: %s", ErrNoVoice, strings.Join(reasons, "; "))
}

// fail records one failure, opens the breaker at the threshold, and logs why the chain is moving on.
func (c *Chain) fail(e *entry, stage string, err error) {
	now := c.opts.Now()
	e.mu.Lock()
	e.failures++
	e.okUntil = time.Time{}
	e.lastError = err.Error()
	opened := e.failures >= c.opts.Threshold
	if opened {
		e.openUntil = now.Add(c.opts.Cooldown)
	}
	failures := e.failures
	e.mu.Unlock()

	c.opts.Logger.Warn("voice entry failed, moving on", "entry", e.driver.Name(), "stage", stage,
		"failures", failures, "breaker_open", opened, "error", err)
}

func (e *entry) open(now time.Time) (time.Time, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.openUntil.IsZero() {
		return time.Time{}, false
	}
	if !now.Before(e.openUntil) {
		// The cooldown is over. Half-open: let one attempt through, with the count one short of the threshold,
		// so a failure re-opens the breaker straight away rather than needing three more.
		e.openUntil = time.Time{}
		e.failures = max(e.failures-1, 0)
		return time.Time{}, false
	}
	return e.openUntil, true
}

func (e *entry) trusted(now time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return now.Before(e.okUntil)
}

func (e *entry) succeed(trustUntil time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failures = 0
	e.openUntil = time.Time{}
	e.lastError = ""
	e.okUntil = trustUntil
}

// Status is one entry's breaker as the voices endpoint reports it.
type Status struct {
	Name       string
	Model      string
	Capability Capability
	Failures   int
	OpenUntil  time.Time
	LastError  string
	// Online is the answer to a live probe made for this report, not the breaker's memory. Statuses() does
	// not probe and leaves it false; Catalogue() probes every entry and fills it in.
	Online bool
}

func (e *entry) status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Status{
		Name:       e.driver.Name(),
		Model:      e.driver.Model(),
		Capability: e.driver.Capability(),
		Failures:   e.failures,
		OpenUntil:  e.openUntil,
		LastError:  e.lastError,
	}
}

// Statuses reports every entry's breaker state, in chain order, without probing anything.
func (c *Chain) Statuses() []Status {
	out := make([]Status, 0, len(c.entries))
	for _, e := range c.entries {
		out = append(out, e.status())
	}
	return out
}

// Voicer is a driver that can list the voices it has. It is optional: an entry that cannot is skipped when the
// catalogue is built, and the request still works.
type Voicer interface {
	Voices(ctx context.Context) ([]string, error)
}

// Model is one catalogue row: a model, what it can do and costs, and the entries that serve it.
type Model struct {
	ID         string
	Capability Capability
	Entries    []Status
}

// Catalogue lists the models the chain can serve, in chain order, each with its capability and the state of
// every entry behind it. A model's capability is taken from the first entry that serves it.
//
// Each entry is probed live, all in parallel, and `Online` is that answer. A breaker that has not tripped yet
// only means nobody has asked it recently, which is why the breaker's counters cannot stand in for health.
// Each probe is bounded by its entry's deadline (the tailnet default, or the driver's own for an internet
// entry) and touches no breaker and no failure count: a page asking what is online must not change what the
// chain will do.
func (c *Chain) Catalogue(ctx context.Context) []Model {
	statuses := c.Statuses()
	var wg sync.WaitGroup
	for i, e := range c.entries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			probeCtx, cancel := context.WithTimeout(ctx, c.probeTimeout(e.driver))
			defer cancel()
			statuses[i].Online = e.driver.Probe(probeCtx) == nil
		}()
	}
	wg.Wait()

	var out []Model
	for _, status := range statuses {
		i := slices.IndexFunc(out, func(m Model) bool { return m.ID == status.Model })
		if i < 0 {
			out = append(out, Model{ID: status.Model, Capability: c.capability(status.Model)})
			i = len(out) - 1
		}
		out[i].Entries = append(out[i].Entries, status)
	}
	return out
}

func (c *Chain) capability(model string) Capability {
	for _, e := range c.entries {
		if e.driver.Model() == model {
			return e.driver.Capability()
		}
	}
	return Capability{}
}

// Voices lists the voices of a model from the first entry that answers. An entry that cannot answer a probe
// is skipped without being asked for its list, so a sleeping Mac costs half a second here and not a hung
// page. Probes here touch no breaker: this is a read, not a narration attempt.
func (c *Chain) Voices(ctx context.Context, model string) ([]string, error) {
	var reasons []string
	for _, e := range c.entries {
		v, ok := e.driver.(Voicer)
		if !ok || e.driver.Model() != model {
			continue
		}
		if until, open := e.open(c.opts.Now()); open {
			reasons = append(reasons, fmt.Sprintf("%s: breaker open until %s", e.driver.Name(), until.Format("15:04:05")))
			continue
		}
		probeCtx, cancelProbe := context.WithTimeout(ctx, c.probeTimeout(e.driver))
		probeErr := e.driver.Probe(probeCtx)
		cancelProbe()
		if probeErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			reasons = append(reasons, probeErr.Error())
			continue
		}
		askCtx, cancel := context.WithTimeout(ctx, max(c.opts.ProbeTimeout*4, c.probeTimeout(e.driver)))
		voices, err := v.Voices(askCtx)
		cancel()
		if err == nil {
			return voices, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		reasons = append(reasons, err.Error())
	}
	if len(reasons) == 0 {
		return nil, fmt.Errorf("%w: no entry can list voices for model %q", ErrNoVoice, model)
	}
	return nil, fmt.Errorf("%w: %s", ErrNoVoice, strings.Join(reasons, "; "))
}

// speakTimeout is how long one request may take: a chunk's budget for a sentence, a chapter's for a chapter.
func (c *Chain) speakTimeout(granularity string) time.Duration {
	if granularity == GranularityChapter {
		return c.opts.ChapterSpeakTimeout
	}
	return c.opts.SpeakTimeout
}
