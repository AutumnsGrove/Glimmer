package voice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// fake is a driver whose answers the test scripts, and which counts what it was asked.
type fake struct {
	name       string
	model      string
	capability Capability
	probeErr   error
	// probeSeq is answered first, one per probe, before probeErr takes over: a box that is not up yet and then is.
	probeSeq []error
	speakErr error
	probes   int
	speaks   int
	// blockUntilDone makes Speak wait for its context, to prove the chain bounds a render.
	blockUntilDone bool
	// probeBudget is the deadline this entry asks for (Prober), zero for the chain's default.
	probeBudget time.Duration
	// probeNeed, when set, makes Probe fail unless its context has at least this long left.
	probeNeed time.Duration
	// duration is the length the fake claims to have produced, which is what the chain prices.
	duration int
	// costMicros is set by a driver that knows its own bill.
	costMicros int
}

func (f *fake) Name() string { return f.name }
func (f *fake) Model() string {
	if f.model == "" {
		return ModelKokoro
	}
	return f.model
}

func (f *fake) Capability() Capability {
	if f.capability.Timings == "" {
		return Capability{Timings: "word", Granularity: GranularitySentence}
	}
	return f.capability
}

func (f *fake) Probe(ctx context.Context) error {
	f.probes++
	if f.probeNeed > 0 {
		if dl, ok := ctx.Deadline(); !ok || time.Until(dl) < f.probeNeed {
			return errors.New("probe deadline too short")
		}
	}
	if len(f.probeSeq) > 0 {
		err := f.probeSeq[0]
		f.probeSeq = f.probeSeq[1:]
		return err
	}
	return f.probeErr
}

func (f *fake) ProbeTimeout() time.Duration { return f.probeBudget }

func (f *fake) Speak(ctx context.Context, req Request) (Result, error) {
	f.speaks++
	if f.blockUntilDone {
		<-ctx.Done()
		return Result{}, ctx.Err()
	}
	if f.speakErr != nil {
		return Result{}, f.speakErr
	}
	return Result{
		Audio: []byte(f.name), Source: f.name, Voice: req.Voice,
		DurationMS: f.duration, CostMicros: f.costMicros,
	}, nil
}

// clock is a time the test moves by hand.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time          { return c.now }
func (c *clock) advance(d time.Duration) { c.now = c.now.Add(d) }

func newClock() *clock { return &clock{now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)} }

var req = Request{Text: "Hello there.", Model: ModelKokoro, Voice: "af_heart"}

func TestTheFirstHealthyEntryAnswersAndTheRestAreNotAsked(t *testing.T) {
	air, mini := &fake{name: "air"}, &fake{name: "mini"}
	chain := NewChain([]Driver{air, mini}, Options{Now: newClock().Now})

	res, err := chain.Speak(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "air" {
		t.Errorf("answered by %q, want air", res.Source)
	}
	if mini.probes != 0 || mini.speaks != 0 {
		t.Errorf("the second entry was touched (%d probes, %d speaks) though the first answered", mini.probes, mini.speaks)
	}
}

func TestAFailedProbeFallsThroughAndSaysWhy(t *testing.T) {
	air := &fake{name: "air", probeErr: errors.New("connection refused")}
	mini := &fake{name: "mini"}
	chain := NewChain([]Driver{air, mini}, Options{Now: newClock().Now})

	res, err := chain.Speak(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "mini" {
		t.Errorf("answered by %q, want mini", res.Source)
	}
	if air.speaks != 0 {
		t.Error("a box that failed its probe was asked to render anyway")
	}
}

func TestEveryEntryFailingReportsEachReason(t *testing.T) {
	air := &fake{name: "air", speakErr: errors.New("model is still loading")}
	mini := &fake{name: "mini", probeErr: errors.New("timeout")}
	chain := NewChain([]Driver{air, mini}, Options{Now: newClock().Now})

	_, err := chain.Speak(t.Context(), req)

	if !errors.Is(err, ErrNoVoice) {
		t.Fatalf("error = %v, want ErrNoVoice", err)
	}
	for _, want := range []string{"air: model is still loading", "mini: timeout"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

func TestThreeFailuresOpenTheBreakerAndASleepingBoxCostsOneTimeoutNotOnePerChunk(t *testing.T) {
	clk := newClock()
	air := &fake{name: "air", probeErr: errors.New("timeout")}
	mini := &fake{name: "mini"}
	chain := NewChain([]Driver{air, mini}, Options{Now: clk.Now})

	for range 10 {
		if _, err := chain.Speak(t.Context(), req); err != nil {
			t.Fatal(err)
		}
	}

	if air.probes != DefaultThreshold {
		t.Errorf("the dead box was probed %d times in ten chunks, want %d (the breaker should open)", air.probes, DefaultThreshold)
	}
	if got := chain.Statuses()[0]; got.OpenUntil.IsZero() || got.Failures != DefaultThreshold {
		t.Errorf("status = %+v, want an open breaker after %d failures", got, DefaultThreshold)
	}
}

func TestTheBreakerHalfOpensAfterTheCooldownAndOneFailureReopensIt(t *testing.T) {
	clk := newClock()
	air := &fake{name: "air", probeErr: errors.New("timeout")}
	mini := &fake{name: "mini"}
	chain := NewChain([]Driver{air, mini}, Options{Now: clk.Now})
	for range DefaultThreshold {
		_, _ = chain.Speak(t.Context(), req)
	}
	probesWhenOpened := air.probes

	clk.advance(DefaultCooldown - time.Second)
	_, _ = chain.Speak(t.Context(), req)
	if air.probes != probesWhenOpened {
		t.Fatal("the box was probed before the cooldown was over")
	}

	clk.advance(2 * time.Second)
	_, _ = chain.Speak(t.Context(), req)
	if air.probes != probesWhenOpened+1 {
		t.Fatalf("probes = %d, want one trial after the cooldown", air.probes)
	}

	_, _ = chain.Speak(t.Context(), req)
	if air.probes != probesWhenOpened+1 {
		t.Errorf("the box was tried a second time at once: one failed trial should reopen the breaker, not need three more")
	}
}

func TestARecoveredBoxIsUsedAgainAndItsCountResets(t *testing.T) {
	clk := newClock()
	air := &fake{name: "air", probeErr: errors.New("asleep")}
	mini := &fake{name: "mini"}
	chain := NewChain([]Driver{air, mini}, Options{Now: clk.Now})
	for range DefaultThreshold {
		_, _ = chain.Speak(t.Context(), req)
	}

	air.probeErr = nil
	clk.advance(DefaultCooldown + time.Second)
	res, err := chain.Speak(t.Context(), req)

	if err != nil || res.Source != "air" {
		t.Fatalf("got %q, %v; want the recovered box to answer", res.Source, err)
	}
	if got := chain.Statuses()[0]; got.Failures != 0 || !got.OpenUntil.IsZero() || got.LastError != "" {
		t.Errorf("status after recovery = %+v, want it clean", got)
	}
}

func TestASuccessVouchesForTheBoxSoARunDoesNotProbeEveryChunk(t *testing.T) {
	clk := newClock()
	air := &fake{name: "air"}
	chain := NewChain([]Driver{air}, Options{Now: clk.Now})

	for range 20 {
		if _, err := chain.Speak(t.Context(), req); err != nil {
			t.Fatal(err)
		}
	}
	if air.probes != 1 {
		t.Errorf("twenty chunks probed %d times, want 1", air.probes)
	}

	clk.advance(trustedFor + time.Second)
	_, _ = chain.Speak(t.Context(), req)
	if air.probes != 2 {
		t.Errorf("probes = %d after the trust lapsed, want 2", air.probes)
	}
}

func TestAVoiceOneBoxDoesNotHaveCachedMovesOnToTheNext(t *testing.T) {
	air := &fake{name: "air", speakErr: Unavailable("voice %q is not cached", "af_nicole")}
	mini := &fake{name: "mini"}
	chain := NewChain([]Driver{air, mini}, Options{Now: newClock().Now})

	res, err := chain.Speak(t.Context(), req)
	if err != nil || res.Source != "mini" {
		t.Fatalf("got %q, %v; want the mini to answer a voice the air lacks", res.Source, err)
	}
	if got := chain.Statuses()[0]; got.Failures != 0 || !got.OpenUntil.IsZero() {
		t.Errorf("a missing cached voice counted as a failure: %+v", got)
	}
}

func TestARejectedRequestStopsTheChainAndIsNotTheBoxsFault(t *testing.T) {
	air := &fake{name: "air", speakErr: Rejected("voice %q is not cached", "nope")}
	paid := &fake{name: "paid"}
	chain := NewChain([]Driver{air, paid}, Options{Now: newClock().Now})

	for range 5 {
		_, err := chain.Speak(t.Context(), req)
		if !errors.Is(err, ErrRejected) {
			t.Fatalf("error = %v, want ErrRejected", err)
		}
	}

	if paid.probes != 0 || paid.speaks != 0 {
		t.Error("a request the first box refused was sent on to the next, which may cost money")
	}
	if got := chain.Statuses()[0]; got.Failures != 0 || !got.OpenUntil.IsZero() {
		t.Errorf("five rejected requests tripped the breaker: %+v", got)
	}
}

func TestACancelledCallerIsNobodysFailure(t *testing.T) {
	air := &fake{name: "air", blockUntilDone: true}
	chain := NewChain([]Driver{air}, Options{Now: newClock().Now})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := chain.Speak(ctx, req)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if got := chain.Statuses()[0]; got.Failures != 0 {
		t.Errorf("a cancelled request counted as %d failure(s) against the box", got.Failures)
	}
}

func TestARenderIsBoundedByTheSpeakTimeout(t *testing.T) {
	air := &fake{name: "air", blockUntilDone: true}
	chain := NewChain([]Driver{air}, Options{Now: newClock().Now, SpeakTimeout: 20 * time.Millisecond})

	_, err := chain.Speak(t.Context(), req)

	if !errors.Is(err, ErrNoVoice) {
		t.Fatalf("error = %v, want ErrNoVoice: a hung box is a failure, not a hang", err)
	}
	if got := chain.Statuses()[0]; got.Failures != 1 {
		t.Errorf("failures = %d, want 1", got.Failures)
	}
}

func TestOnlyEntriesThatServeTheModelAreTried(t *testing.T) {
	kokoro := &fake{name: "air"}
	other := &fake{name: "other", model: "some-other-model"}
	chain := NewChain([]Driver{kokoro, other}, Options{Now: newClock().Now})

	res, err := chain.Speak(t.Context(), Request{Text: "Hi.", Model: "some-other-model", Voice: "v"})

	if err != nil || res.Source != "other" {
		t.Fatalf("got %q, %v; want the entry that serves the model", res.Source, err)
	}
	if kokoro.probes != 0 {
		t.Error("an entry for a different model was probed")
	}
	if _, err := chain.Speak(t.Context(), Request{Text: "Hi.", Model: "nobody-has-this", Voice: "v"}); !errors.Is(err, ErrNoVoice) {
		t.Errorf("a model no entry serves gave %v, want ErrNoVoice", err)
	}
	if !chain.Serves(ModelKokoro) || chain.Serves("nobody-has-this") {
		t.Error("Serves disagrees with the configured entries")
	}
}

// voicer is a fake that can also list voices.
type voicer struct {
	fake
	voices []string
	err    error
}

func (v *voicer) Voices(context.Context) ([]string, error) { return v.voices, v.err }

func TestTheCatalogueGroupsEntriesUnderTheirModelInChainOrder(t *testing.T) {
	chain := NewChain([]Driver{
		&fake{name: "air"},
		&fake{name: "paid", model: "other-model"},
		&fake{name: "mini"},
	}, Options{Now: newClock().Now})

	got := chain.Catalogue(t.Context())

	if len(got) != 2 || got[0].ID != ModelKokoro || got[1].ID != "other-model" {
		t.Fatalf("catalogue = %+v, want kokoro then other-model", got)
	}
	if len(got[0].Entries) != 2 || got[0].Entries[0].Name != "air" || got[0].Entries[1].Name != "mini" {
		t.Errorf("kokoro entries = %+v, want air then mini", got[0].Entries)
	}
	if got[0].Capability.Timings != "word" {
		t.Errorf("capability = %+v", got[0].Capability)
	}
}

func TestVoicesComeFromTheFirstEntryThatCanSay(t *testing.T) {
	asleep := &voicer{fake: fake{name: "air"}, err: errors.New("timeout")}
	awake := &voicer{fake: fake{name: "mini"}, voices: []string{"af_heart"}}
	chain := NewChain([]Driver{asleep, awake}, Options{Now: newClock().Now})

	got, err := chain.Voices(t.Context(), ModelKokoro)

	if err != nil || len(got) != 1 || got[0] != "af_heart" {
		t.Fatalf("Voices = %v, %v; want the second entry's list", got, err)
	}
	if _, err := chain.Voices(t.Context(), "nobody-has-this"); !errors.Is(err, ErrNoVoice) {
		t.Errorf("a model no entry serves gave %v, want ErrNoVoice", err)
	}
}

func TestTheCatalogueProbesEachEntryAndLeavesTheBreakerAlone(t *testing.T) {
	air := &fake{name: "air"}
	mini := &fake{name: "mini", probeErr: errors.New("connection refused")}
	chain := NewChain([]Driver{air, mini}, Options{Now: newClock().Now})

	entries := chain.Catalogue(t.Context())[0].Entries

	if len(entries) != 2 || !entries[0].Online || entries[1].Online {
		t.Fatalf("entries = %+v, want air online and mini asleep", entries)
	}
	if air.probes != 1 || mini.probes != 1 {
		t.Errorf("probes = %d and %d, want one each", air.probes, mini.probes)
	}
	if entries[1].Failures != 0 || !entries[1].OpenUntil.IsZero() {
		t.Errorf("a status probe counted against the breaker: %+v", entries[1])
	}
}

func TestTheCatalogueShowsAnAwakeBoxWhoseBreakerIsStillOpen(t *testing.T) {
	clock := newClock()
	box := &fake{name: "air", probeErr: errors.New("asleep")}
	backup := &fake{name: "mini"}
	chain := NewChain([]Driver{box, backup}, Options{Now: clock.Now})

	for range DefaultThreshold {
		if _, err := chain.Speak(t.Context(), req); err != nil {
			t.Fatalf("Speak = %v, want the backup to answer", err)
		}
		clock.advance(time.Second)
	}
	box.probeErr = nil

	entries := chain.Catalogue(t.Context())[0].Entries

	if !entries[0].Online {
		t.Errorf("box reported offline though its live probe just answered: %+v", entries[0])
	}
	if entries[0].Failures != DefaultThreshold || entries[0].OpenUntil.IsZero() {
		t.Errorf("breaker state = %+v, want it still open from the failures", entries[0])
	}
}

func TestVoicesSkipsAnEntryThatFailsItsProbe(t *testing.T) {
	asleep := &voicer{fake: fake{name: "air", probeErr: errors.New("timeout")}, voices: []string{"wrong"}}
	awake := &voicer{fake: fake{name: "mini"}, voices: []string{"af_heart"}}
	chain := NewChain([]Driver{asleep, awake}, Options{Now: newClock().Now})

	got, err := chain.Voices(t.Context(), ModelKokoro)
	if err != nil || len(got) != 1 || got[0] != "af_heart" {
		t.Fatalf("Voices = %v, %v; want the awake entry's list", got, err)
	}
}

func TestThePaidEntryGetsItsOwnProbeDeadline(t *testing.T) {
	box := &fake{name: "air", probeNeed: time.Second}
	paid := &fake{name: "openrouter", probeBudget: 2 * time.Second, probeNeed: time.Second, capability: Capability{
		Timings: "word", Granularity: GranularityChapter,
	}}
	chain := NewChain([]Driver{box, paid}, Options{ProbeTimeout: 50 * time.Millisecond, Now: newClock().Now})

	entries := chain.Catalogue(t.Context())[0].Entries

	if entries[0].Online {
		t.Errorf("a box needing 1s answered with a 50ms tailnet budget: %+v", entries[0])
	}
	if !entries[1].Online {
		t.Errorf("the paid entry did not get its own probe deadline: %+v", entries[1])
	}
}

func TestVoicesGivesAPaidEntryItsOwnBudget(t *testing.T) {
	paid := &voicer{
		fake:   fake{name: "openrouter", probeBudget: 2 * time.Second, probeNeed: time.Second},
		voices: []string{"af_heart"},
	}
	chain := NewChain([]Driver{paid}, Options{ProbeTimeout: 50 * time.Millisecond, Now: newClock().Now})

	got, err := chain.Voices(t.Context(), ModelKokoro)
	if err != nil || len(got) != 1 || got[0] != "af_heart" {
		t.Fatalf("Voices = %v, %v; want the paid entry's list", got, err)
	}
}

func TestAPaidEntryCanAnswerAChapterWithItsOwnProbeBudget(t *testing.T) {
	paid := &fake{name: "openrouter", probeBudget: 2 * time.Second, probeNeed: time.Second, capability: Capability{
		Timings: "word", Granularity: GranularityChapter,
	}}
	chain := NewChain([]Driver{paid}, Options{ProbeTimeout: 50 * time.Millisecond, Now: newClock().Now})

	res, err := chain.SpeakChapter(t.Context(), req)
	if err != nil || res.Source != "openrouter" {
		t.Fatalf("SpeakChapter = %q, %v; want the paid entry", res.Source, err)
	}
}

func TestASentenceNeverGoesToAChapterPricedEntry(t *testing.T) {
	box := &fake{name: "air", probeErr: errors.New("asleep")}
	paid := &fake{name: "openrouter", capability: Capability{
		Timings: "word", CostPerAudioHourUSD: openRouterCost, Granularity: GranularityChapter,
	}}
	chain := NewChain([]Driver{box, paid}, Options{Now: newClock().Now})

	if _, err := chain.Speak(t.Context(), req); !errors.Is(err, ErrNoVoice) {
		t.Fatalf("a sentence with only a chapter entry gave %v, want ErrNoVoice", err)
	}
	if paid.speaks != 0 {
		t.Error("a sentence was sent to the chapter entry, which would be paid per chunk")
	}
}

func TestAChapterGoesToTheChapterEntryWhenNoBoxWill(t *testing.T) {
	box := &fake{name: "air", probeErr: errors.New("asleep")}
	paid := &fake{name: "openrouter", capability: Capability{
		Timings: "word", CostPerAudioHourUSD: openRouterCost, Granularity: GranularityChapter,
	}}
	chain := NewChain([]Driver{box, paid}, Options{Now: newClock().Now})

	res, err := chain.SpeakChapter(t.Context(), req)
	if err != nil || res.Source != "openrouter" {
		t.Fatalf("got %q, %v; want the chapter entry", res.Source, err)
	}
	if box.speaks != 0 {
		t.Error("the box was asked for a chapter it cannot store")
	}
	if !chain.CanSpeakChapter(ModelKokoro) {
		t.Error("CanSpeakChapter says no with a chapter entry configured")
	}
}

func TestAChapterEntryIsNotAskedWhileABoxAnswers(t *testing.T) {
	box := &fake{name: "air"}
	paid := &fake{name: "openrouter", capability: Capability{Timings: "word", Granularity: GranularityChapter}}
	chain := NewChain([]Driver{box, paid}, Options{Now: newClock().Now})

	if _, err := chain.Speak(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if paid.probes != 0 || paid.speaks != 0 {
		t.Error("the paid entry was touched while a box was healthy")
	}
	if chain.CanSpeakChapter("nobody-has-this") {
		t.Error("CanSpeakChapter says yes for a model no entry serves")
	}
}

func TestEveryEntrysCatalogueRowIsReportedWithIt(t *testing.T) {
	box := &fake{name: "air"}
	paid := &fake{name: "openrouter", capability: Capability{
		Timings: "word", CostPerAudioHourUSD: openRouterCost, Granularity: GranularityChapter,
	}}
	chain := NewChain([]Driver{box, paid}, Options{Now: newClock().Now})

	entries := chain.Catalogue(t.Context())[0].Entries

	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Capability.CostPerAudioHourUSD != 0 {
		t.Errorf("box cost = %v", entries[0].Capability.CostPerAudioHourUSD)
	}
	if entries[1].Capability.CostPerAudioHourUSD != openRouterCost || !entries[1].Capability.IsChapter() {
		t.Errorf("paid row = %+v", entries[1].Capability)
	}
}

func TestAChapterIsBoundedByItsOwnDeadlineNotAChunks(t *testing.T) {
	// A chapter is minutes of synthesis at the provider's rate, so the chunk budget must not apply to it.
	if NewChain(nil, Options{}).opts.ChapterSpeakTimeout <= DefaultSpeakTimeout {
		t.Fatalf("chapter budget %v is not larger than the chunk budget %v",
			NewChain(nil, Options{}).opts.ChapterSpeakTimeout, DefaultSpeakTimeout)
	}

	paid := &fake{name: "openrouter", blockUntilDone: true, capability: Capability{
		Timings: "word", Granularity: GranularityChapter,
	}}
	chain := NewChain([]Driver{paid}, Options{
		Now: newClock().Now, SpeakTimeout: time.Minute, ChapterSpeakTimeout: 20 * time.Millisecond,
	})
	started := time.Now()
	_, err := chain.SpeakChapter(t.Context(), req)
	if err == nil {
		t.Fatal("a render that never answers returned success")
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("chapter request ran %v; it was not bounded by the chapter budget", elapsed)
	}
}

func TestABoxSaysWhichUnitItSpeaks(t *testing.T) {
	box, err := NewBox("https://voicebox.example:8880", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := box.Capability().Granularity; got != GranularitySentence {
		t.Errorf("box granularity = %q, want %q", got, GranularitySentence)
	}
}

func TestACapabilityPricesAnAnswer(t *testing.T) {
	box := Capability{Timings: "word", Granularity: GranularitySentence}
	paid := Capability{Timings: "word", Granularity: GranularityChapter, CostPerAudioHourUSD: 0.054}

	for _, tc := range []struct {
		name     string
		cap      Capability
		duration int
		want     int
	}{
		{"a box we own", box, 3_600_000, 0},
		{"an hour at the measured rate", paid, 3_600_000, 54_000},
		{"thirty-seven minutes of it", paid, 2_236_512, 33_548},
		{"a sentence", paid, 5_200, 78},
		{"a recording of nothing", paid, 0, 0},
	} {
		if got := tc.cap.CostMicros(tc.duration); got != tc.want {
			t.Errorf("%s: %d micros, want %d", tc.name, got, tc.want)
		}
	}
}

func TestTheChainPricesAnAnswerFromTheEntryThatGaveIt(t *testing.T) {
	paid := &fake{
		name:       "provider",
		capability: Capability{Timings: "word", Granularity: GranularityChapter, CostPerAudioHourUSD: 0.054},
	}
	c := NewChain([]Driver{paid}, Options{})
	// The driver's own duration is what is billed, so the chain needs the result rather than the request.
	paid.duration = 3_600_000

	res, err := c.SpeakChapter(t.Context(), Request{Model: ModelKokoro, Voice: "af_heart"})
	if err != nil {
		t.Fatal(err)
	}
	if res.CostMicros != 54_000 {
		t.Errorf("cost = %d micros, want 54000", res.CostMicros)
	}
}

// graceChain is a chain with a start-up grace and a clock that only moves when the chain waits, so a test sees
// exactly how long it waited and never waits itself.
func graceChain(drivers []Driver, grace time.Duration) (*Chain, *clock, *[]time.Duration) {
	clk := newClock()
	var waits []time.Duration
	chain := NewChain(drivers, Options{
		Now: clk.Now, StartGrace: grace, StartRetry: 2 * time.Second,
		Sleep: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			waits = append(waits, d)
			clk.advance(d)
			return nil
		},
	})
	return chain, clk, &waits
}

func TestAProbeThatFailsWhileTheProcessIsStartingIsNotAFailure(t *testing.T) {
	air := &fake{name: "air", probeSeq: []error{errors.New("context deadline exceeded")}}
	chain, _, waits := graceChain([]Driver{air}, 30*time.Second)

	if _, err := chain.Speak(t.Context(), req); err != nil {
		t.Fatalf("speak = %v, want the second probe to find the box up", err)
	}
	if got := chain.Statuses()[0]; got.Failures != 0 || !got.OpenUntil.IsZero() {
		t.Errorf("status = %+v, want no failure: nothing was sent and the network was not up yet", got)
	}
	if len(*waits) != 1 || air.probes != 2 {
		t.Errorf("waited %d times and probed %d, want one wait and two probes", len(*waits), air.probes)
	}
}

func TestACallerIsNotToldNoVoiceWhileTheGraceCouldStillHelp(t *testing.T) {
	// Every probe fails for the whole grace. The caller must hear that only after the grace is over, and the
	// breaker must see exactly the failure that came after it.
	air := &fake{name: "air", probeErr: errors.New("no route")}
	chain, clk, waits := graceChain([]Driver{air}, 5*time.Second)

	_, err := chain.Speak(t.Context(), req)
	if !errors.Is(err, ErrNoVoice) {
		t.Fatalf("speak = %v, want ErrNoVoice once the grace is spent", err)
	}
	if clk.now.Sub(newClock().now) < 5*time.Second {
		t.Errorf("gave up after %v, want it to have waited out the 5 s grace", clk.now.Sub(newClock().now))
	}
	if got := chain.Statuses()[0]; got.Failures != 1 {
		t.Errorf("failures = %d, want 1: only the probe after the grace counts", got.Failures)
	}
	if len(*waits) != 3 {
		t.Errorf("waited %d times, want 3 retries across 5 s at 2 s", len(*waits))
	}
}

func TestARenderThatFailsDuringTheGraceStillCounts(t *testing.T) {
	// A probe that answered and a render that failed means something was sent. That is a real failure.
	air := &fake{name: "air", speakErr: errors.New("model crashed")}
	chain, _, waits := graceChain([]Driver{air}, 30*time.Second)

	if _, err := chain.Speak(t.Context(), req); !errors.Is(err, ErrNoVoice) {
		t.Fatalf("speak = %v, want ErrNoVoice", err)
	}
	if got := chain.Statuses()[0]; got.Failures != 1 {
		t.Errorf("failures = %d, want 1: the grace forgives a probe, not a render", got.Failures)
	}
	if len(*waits) != 0 {
		t.Errorf("waited %d times, want none: nothing was forgiven, so a retry would only spend more", len(*waits))
	}
}

func TestACancelledCallerEndsTheGraceWait(t *testing.T) {
	air := &fake{name: "air", probeErr: errors.New("no route")}
	chain, _, _ := graceChain([]Driver{air}, 30*time.Second)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := chain.Speak(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatalf("speak = %v, want the caller's cancellation, not a wait", err)
	}
}

func TestWithNoGraceAFailedProbeCountsAtOnce(t *testing.T) {
	air := &fake{name: "air", probeErr: errors.New("timeout")}
	chain := NewChain([]Driver{air}, Options{Now: newClock().Now})
	if _, err := chain.Speak(t.Context(), req); !errors.Is(err, ErrNoVoice) {
		t.Fatalf("speak = %v", err)
	}
	if got := chain.Statuses()[0]; got.Failures != 1 {
		t.Errorf("failures = %d, want 1", got.Failures)
	}
}

func TestAPassWithARealRenderFailureIsNotRetriedBecauseAnotherProbeWasForgiven(t *testing.T) {
	// One box is not up yet and another really failed a render. Retrying would send the render again and could
	// open its breaker inside one call, so the pass returns at once with the render's own reason.
	air := &fake{name: "air", probeErr: errors.New("no route")}
	mini := &fake{name: "mini", speakErr: errors.New("model crashed")}
	chain, _, waits := graceChain([]Driver{air, mini}, 30*time.Second)

	_, err := chain.Speak(t.Context(), req)
	if !errors.Is(err, ErrNoVoice) || !strings.Contains(err.Error(), "model crashed") {
		t.Fatalf("speak = %v, want ErrNoVoice with the render's reason kept", err)
	}
	if mini.speaks != 1 || len(*waits) != 0 {
		t.Errorf("the render was sent %d times after %d waits, want once and none", mini.speaks, len(*waits))
	}
	if got := chain.Statuses()[1]; got.Failures != 1 || !got.OpenUntil.IsZero() {
		t.Errorf("mini = %+v, want one failure and no open breaker", got)
	}
	if got := chain.Statuses()[0]; got.Failures != 0 {
		t.Errorf("air = %+v, want its forgiven probe not counted", got)
	}
}
