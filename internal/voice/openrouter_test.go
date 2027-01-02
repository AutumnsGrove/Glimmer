package voice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// openRouter serves a driver pointed at a fake OpenRouter, with a base URL the driver can be told about.
func openRouter(t *testing.T, handler http.HandlerFunc) *OpenRouter {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	o, err := NewOpenRouter("test-key", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	o.base = mustURL(t, srv.URL+"/api/v1")
	return o
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// silentFrames is an MPEG-2 Layer III stream at 24 kHz mono: the shape OpenRouter's Kokoro returns. Two
// frames are 48 ms, which is enough to prove the file is read and not guessed at.
func silentFrames(n int) []byte {
	var out []byte
	for range n {
		out = append(out, 0xFF, 0xF3, 0x84, 0xC0)
		out = append(out, make([]byte, 192-4)...)
	}
	return out
}

func TestSpeakReadsTheProvidersAudioAndWords(t *testing.T) {
	const text = "The curb was wet."
	var sent map[string]any
	var path string
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&sent)
		timed(map[string]any{
			"audio":      base64.StdEncoding.EncodeToString(silentFrames(2)),
			"media_type": "audio/mpeg",
			"words": []map[string]any{
				{"text": "The", "start": 0, "end": 0.2},
				{"text": "curb", "start": 0.2, "end": 0.4},
				{"text": "was", "start": 0.4, "end": 0.6},
				{"text": "wet.", "start": 0.6, "end": 0.9},
			},
		}, http.StatusOK)(w, r)
	})

	res, err := o.Speak(t.Context(), Request{Text: text, Model: ModelKokoro, Voice: "af_heart"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v1/audio/speech" {
		t.Errorf("posted to %q", path)
	}
	if got := sent["model"]; got != openRouterModel {
		t.Errorf("model = %v, want %s", got, openRouterModel)
	}
	if got, ok := sent["timestamp_granularities"].([]any); !ok || len(got) != 1 || got[0] != "word" {
		t.Errorf("timestamp_granularities = %v", sent["timestamp_granularities"])
	}
	if len(res.Words) != 4 {
		t.Fatalf("got %d words", len(res.Words))
	}
	// The punctuation stays in the text and out of the word: "wet." ends at the n.
	if got := text[res.Words[3].Start:res.Words[3].End]; got != "wet" {
		t.Errorf("last word slices %q, want wet", got)
	}
	if res.DurationMS != 48 || res.SampleRate != 24000 || res.Channels != 1 {
		t.Errorf("audio read as %d ms, %d Hz, %d ch", res.DurationMS, res.SampleRate, res.Channels)
	}
	if res.Source != "127.0.0.1" || res.Voice != "af_heart" {
		t.Errorf("source = %q, voice = %q", res.Source, res.Voice)
	}
}

func TestThePaidEntryAsksForALongerProbeDeadlineThanATailnetBox(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) { t.Fatal("no request needed") })
	if o.ProbeTimeout() <= DefaultProbeTimeout {
		t.Errorf("paid probe deadline = %v, want more than the tailnet's %v", o.ProbeTimeout(), DefaultProbeTimeout)
	}
}

func TestSpeakRefusesAChapterPastTheModelsReach(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("a request that cannot fit should never be sent")
	})
	_, err := o.Speak(t.Context(), Request{
		Text: strings.Repeat("word ", openRouterMaxInput), Model: ModelKokoro, Voice: "af_heart",
	})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want a rejection", err)
	}
}

// The provider that serves word timings takes 10,000 characters and no more.
func TestSpeakDoesNotSendWhatTheProviderWouldRefuse(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("a request past the provider's limit should never be sent")
	})
	_, err := o.Speak(t.Context(), Request{
		Text: strings.Repeat("a", 10_001), Model: ModelKokoro, Voice: "af_heart",
	})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want a rejection", err)
	}
}

func TestSpeakSortsAProviderRefusalIntoTheRequestsFault(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"voice not found"}}`, http.StatusBadRequest)
	})
	_, err := o.Speak(t.Context(), Request{Text: "Hello.", Model: ModelKokoro, Voice: "nope"})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want a rejection", err)
	}
	if !strings.Contains(err.Error(), "voice not found") {
		t.Errorf("err = %v, want the provider's own reason", err)
	}
}

func TestSpeakDoesNotBlameTheRequestForAnEmptyAccount(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"insufficient credits"}}`, http.StatusPaymentRequired)
	})
	_, err := o.Speak(t.Context(), Request{Text: "Hello.", Model: ModelKokoro, Voice: "af_heart"})
	if err == nil || errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want the entry's own failure", err)
	}
}

func TestSpeakTreatsAProvider404AsTheRequestsFault(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"No endpoints found that support timestamp_granularities word"}}`, http.StatusNotFound)
	})
	_, err := o.Speak(t.Context(), Request{Text: "Hello.", Model: ModelKokoro, Voice: "af_heart"})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want ErrRejected: a provider 404 is permanent, not a cache miss", err)
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, must not fall through as ErrUnavailable", err)
	}
}

func TestSpeakRefusesAudioItsOwnFrameHeadersCannotConfirm(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		timed(map[string]any{
			"audio": base64.StdEncoding.EncodeToString([]byte("not an mp3 at all")),
			"words": []map[string]any{{"text": "Hello", "start": 0, "end": 0.5}},
		}, http.StatusOK)(w, r)
	})
	_, err := o.Speak(t.Context(), Request{Text: "Hello.", Model: ModelKokoro, Voice: "af_heart"})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want a rejection: a billed answer must not be asked for again", err)
	}
}

func TestSpeakRefusesAWordThatIsNotInTheText(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		timed(map[string]any{
			"audio": base64.StdEncoding.EncodeToString(silentFrames(1)),
			"words": []map[string]any{{"text": "Goodbye", "start": 0, "end": 0.5}},
		}, http.StatusOK)(w, r)
	})
	_, err := o.Speak(t.Context(), Request{Text: "Hello.", Model: ModelKokoro, Voice: "af_heart"})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want a rejection: a billed answer must not be asked for again", err)
	}
}

func TestAlignWordsKeepsPunctuationInTheTextAndOutOfTheWord(t *testing.T) {
	text := `He said, "Bother!" and left.`
	words, err := alignWords(text, []orWord{
		{Text: "He", Start: 0, End: 0.1},
		{Text: "said,", Start: 0.1, End: 0.2},
		{Text: `"Bother!"`, Start: 0.2, End: 0.3},
		{Text: "and", Start: 0.3, End: 0.4},
		{Text: "left.", Start: 0.4, End: 0.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"He", "said", "Bother", "and", "left"}
	for i, w := range want {
		if got := text[words[i].Start:words[i].End]; got != w {
			t.Errorf("word %d slices %q, want %q", i, got, w)
		}
	}
}

func TestAlignWordsSkipsATokenThatIsOnlyPunctuation(t *testing.T) {
	text := "Wait - don't go."
	words, err := alignWords(text, []orWord{
		{Text: "Wait", Start: 0, End: 0.1},
		{Text: "-", Start: 0.1, End: 0.2},
		{Text: "don't", Start: 0.2, End: 0.3},
		{Text: "go.", Start: 0.3, End: 0.4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 3 || text[words[1].Start:words[1].End] != "don't" {
		t.Fatalf("words = %+v", words)
	}
}

func TestAlignWordsFoldsStraightAndCurlyApostrophes(t *testing.T) {
	text := "Don\u2019t stop."
	words, err := alignWords(text, []orWord{
		{Text: "Don't", Start: 0, End: 0.2},
		{Text: "stop.", Start: 0.2, End: 0.4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := text[words[0].Start:words[0].End]; got != "Don\u2019t" {
		t.Errorf("first word slices %q, want the curly form", got)
	}
}

func TestAlignWordsPutsARepeatedWordInItsOwnPlace(t *testing.T) {
	text := "the cat and the hat"
	words, err := alignWords(text, []orWord{
		{Text: "the", Start: 0, End: 0.1},
		{Text: "cat", Start: 0.1, End: 0.2},
		{Text: "and", Start: 0.2, End: 0.3},
		{Text: "the", Start: 0.3, End: 0.4},
		{Text: "hat", Start: 0.4, End: 0.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if words[3].Start != 12 {
		t.Errorf("second the starts at %d, want 12", words[3].Start)
	}
}

func TestAlignWordsIgnoresCaseAndCountsBytes(t *testing.T) {
	text := "Café O'Brien"
	words, err := alignWords(text, []orWord{
		{Text: "café", Start: 0, End: 0.5},
		{Text: "O'Brien", Start: 0.5, End: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := text[words[0].Start:words[0].End]; got != "Café" {
		t.Errorf("first word slices %q", got)
	}
	if words[1].Start != 6 {
		t.Errorf("second word starts at byte %d, want 6", words[1].Start)
	}
}

func TestVoicesComeFromTheProvidersOwnCatalogue(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/audio/speech/models" {
			t.Errorf("asked %q", r.URL.Path)
		}
		timed(map[string]any{"data": []map[string]any{{
			"id": openRouterModel,
			"output_modalities": []map[string]any{{
				"type": "speech",
				"supported_parameters": map[string]any{
					"voice": map[string]any{"type": "enum", "values": []string{"af_heart", "af_bella"}},
				},
			}},
		}}}, http.StatusOK)(w, r)
	})
	voices, err := o.Voices(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(voices) != 2 || voices[0] != "af_heart" {
		t.Errorf("voices = %v", voices)
	}
}

func TestProbeFailsOnAKeyTheProviderRefuses(t *testing.T) {
	o := openRouter(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"unauthorised"}}`, http.StatusUnauthorized)
	})
	if err := o.Probe(context.Background()); err == nil {
		t.Fatal("a refused key probed healthy")
	}
}

func TestNewOpenRouterRefusesAnEmptyKey(t *testing.T) {
	if _, err := NewOpenRouter("  ", nil); err == nil {
		t.Fatal("built an entry that could never answer")
	}
}
