// Package voice turns text into audio plus the word times that make read-along possible, by asking a voice
// box over HTTP. It holds the driver interface (D2), the one driver the box needs, and the chain that tries
// them in order behind a circuit breaker (PLAN.md, "The chain").
//
// Nothing here knows about documents, segments or the database: it takes a string and returns bytes and
// offsets into that string. That is what lets the queue be tested with a fake that never opens a socket.
package voice

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
)

// Request is one unit of narration. Text is what the engine hears, which is the spoken form of a chunk
// (internal/text), not the canonical text; the offsets in Result are into this string.
type Request struct {
	Text  string
	Model string
	Voice string
}

// Word is one spoken word. Start and End are byte offsets into Request.Text, whatever unit the engine counted
// in (a driver converts at the edge); the times are milliseconds into
// the audio. They are rounded here, at the edge, because the engines hand back float32 noise such as
// 0.3499999940395355 and nothing downstream should compare those for equality.
type Word struct {
	Start   int
	End     int
	StartMS int
	EndMS   int
}

// Result is one rendition. The audio parameters are what the engine actually produced, not what was asked
// for (D13), because the vault is permanent and the assembly step has to know whether two segments can be
// appended.
type Result struct {
	Audio       []byte
	Words       []Word
	Engine      string
	Model       string
	Voice       string
	SampleRate  int
	Channels    int
	BitrateKbps int
	DurationMS  int
	// CostMicros is what this answer was billed at, in millionths of a dollar, filled in by the chain from the
	// entry's own rate (D36). Zero is the honest answer for a box we own.
	CostMicros int
	// Source is the chain entry that answered, which is what the UI says out loud when one book was narrated
	// by two machines.
	Source string
}

// Capability is what a model can do and costs: the catalogue row (D3). The pipeline reads it; it never asks
// which model it is looking at.
type Capability struct {
	// Timings is how the model reports word times: "word", "char" or "none".
	Timings string
	// CostPerAudioHourUSD is zero for a box we own.
	CostPerAudioHourUSD float64
	// Granularity is the smallest unit the entry can be asked for: a sentence, or a whole chapter. A chapter
	// entry cannot join the segment path, because what it returns is one VBR stream rather than appendable
	// frames (D15). The pipeline reads this, not the entry's name.
	Granularity string
}

// Granularities a capability can name.
const (
	// GranularitySentence is a voice box: speak a chunk, append the frames (D5).
	GranularitySentence = "sentence"
	// GranularityChapter is the paid fallback: speak a chapter in one request and store it whole (D15).
	GranularityChapter = "chapter"
)

// IsChapter reports whether the entry can only speak whole chapters.
func (c Capability) IsChapter() bool { return c.Granularity == GranularityChapter }

// CostMicros is what a recording of this length costs at this entry's rate, in millionths of a dollar. A box we
// own is zero, and so is a recording of nothing. The chain prices every answer this way, so a driver does not
// have to know what it charges, only what it is (D36).
func (c Capability) CostMicros(durationMS int) int {
	if c.CostPerAudioHourUSD <= 0 || durationMS <= 0 {
		return 0
	}
	// A millisecond is a millionth of a second, so the rate per audio hour converts with 3.6: 3,600,000 ms in an
	// hour divided by 1,000,000 micros in a dollar.
	return int(math.Round(float64(durationMS) * c.CostPerAudioHourUSD / 3.6))
}

// Driver is one place text can be turned into speech.
type Driver interface {
	// Name identifies the entry in logs and in the chain's report. It is a host, never a secret.
	Name() string
	// Model is the model this entry serves. The chain skips an entry whose model is not the one requested, so
	// a different model is a different catalogue row rather than a branch on a name (D3, D17).
	Model() string
	// Capability is the catalogue row for the model this entry serves.
	Capability() Capability
	// Probe is a cheap question that answers "would a request succeed right now". It must not do any
	// synthesis, and the chain bounds it with a short deadline.
	Probe(ctx context.Context) error
	// Speak renders one request.
	Speak(ctx context.Context, req Request) (Result, error)
}

// Prober is a driver whose health probe needs a deadline of its own. A tailnet box answers /health in
// milliseconds, while an internet provider may have to fetch its catalogue to answer, so the chain asks the
// driver instead of giving every entry the same 500 ms. A driver that does not implement it gets the default.
type Prober interface {
	ProbeTimeout() time.Duration
}

// ErrRejected marks a failure that belongs to the request, not to the driver: an empty input, an unsupported
// format. The chain returns it at once, because the next entry would refuse the same thing, and the next
// entry may cost money.
var ErrRejected = errors.New("rejected by the voice box")

// Rejected wraps a message as ErrRejected.
func Rejected(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRejected, fmt.Sprintf(format, args...))
}

// ErrUnavailable marks a refusal that belongs to this entry's cache, not to the request: the box answered,
// and it does not have that voice cached. Another box or the paid entry may have it, so the chain moves on
// and counts the entry healthy (D54).
var ErrUnavailable = errors.New("voice not available on this entry")

// Unavailable wraps a message as ErrUnavailable.
func Unavailable(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUnavailable, fmt.Sprintf(format, args...))
}
