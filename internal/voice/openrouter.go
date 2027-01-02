package voice

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// OpenRouter is the paid fallback: the one entry that is there when both Macs are asleep (D17, D35). It
// speaks the same model the boxes do, so the spec a document stores does not change with the entry that
// answered, and it returns native word timings like the boxes.
//
// The shape of the entry is different in one way that matters: a timed response is buffered and capped, and
// the model's context is about three thousand words, so the unit is a chapter and never a sentence (D15).
// Its MP3 is VBR, which is why the pipeline stores what it returns whole rather than appending segments.
const (
	// openRouterModel is the provider's id for the model the boxes serve locally.
	openRouterModel = "hexgrad/kokoro-82m"

	// openRouterCost is the measured price of an audio-hour through OpenRouter (PLAN.md, "The chain").
	openRouterCost = 0.054

	// openRouterMaxInput is the largest request, in bytes, worth sending. Word timings are served by one
	// provider behind OpenRouter, DeepInfra, which refuses more than 10,000 characters with a 400. A byte
	// count is never smaller than a character count, so this refuses locally and never too late.
	openRouterMaxInput = 10_000

	// openRouterProbeTimeout is the deadline for the paid entry's health probe. It fetches the speech
	// catalogue over the internet, 156 KB measured at about half a second, which the chain's 500 ms tailnet
	// deadline refuses. The catalogue is cached for ten minutes, so only a cold or failing probe pays this.
	openRouterProbeTimeout = 3 * time.Second
)

// OpenRouter is a driver for OpenRouter's audio speech endpoint. One driver, one model: a different model
// later is a different entry, not a branch here (D3).
type OpenRouter struct {
	key    string
	client *http.Client
	model  string
	base   *url.URL

	// The catalogue is one call that answers both "is the key good" and "which voices are there", and it is
	// the same document for every probe, so it is kept for a while rather than refetched every 30 seconds.
	mu        sync.Mutex
	catalogue []byte
	fetchedAt time.Time
}

// NewOpenRouter returns the entry. The key is required: an entry that cannot authenticate is not a fallback,
// it is a failure waiting for a book.
func NewOpenRouter(key string, client *http.Client) (*OpenRouter, error) {
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("openrouter: an empty key would fail every request")
	}
	if client == nil {
		client = &http.Client{}
	}
	base, err := url.Parse("https://openrouter.ai/api/v1")
	if err != nil {
		return nil, err
	}
	return &OpenRouter{key: strings.TrimSpace(key), client: client, model: ModelKokoro, base: base}, nil
}

// Name is the provider, never the key.
func (o *OpenRouter) Name() string { return o.base.Hostname() }

// Model is the model this entry serves in Glimmer's own vocabulary, the same one the boxes serve: the spec a
// document stores is about the voice, not the machine that happened to render it (D17).
func (o *OpenRouter) Model() string { return o.model }

// Capability is the catalogue row: native word times, a penny or so an hour, and chapter granularity (D15).
func (o *OpenRouter) Capability() Capability {
	return Capability{Timings: "word", CostPerAudioHourUSD: openRouterCost, Granularity: GranularityChapter}
}

// ProbeTimeout is the entry's own probe deadline (Prober), because its probe crosses the internet.
func (o *OpenRouter) ProbeTimeout() time.Duration { return openRouterProbeTimeout }

// Probe asks for the speech catalogue, which is the cheapest call that proves both the network and the key.
func (o *OpenRouter) Probe(ctx context.Context) error {
	if _, err := o.speechModels(ctx, false); err != nil {
		return fmt.Errorf("probe %s: %w", o.Name(), err)
	}
	return nil
}

// Voices lists the voices this model has on OpenRouter, read from the catalogue's own enum rather than
// guessed or discovered by spending a request on each one.
func (o *OpenRouter) Voices(ctx context.Context) ([]string, error) {
	raw, err := o.speechModels(ctx, false)
	if err != nil {
		return nil, err
	}
	return voicesOf(raw, openRouterModel)
}

// Speak renders one request. The request is a whole chapter, not a sentence, because that is the only unit
// that can be stored without appending VBR frames (D15).
func (o *OpenRouter) Speak(ctx context.Context, req Request) (Result, error) {
	if req.Model != o.model {
		return Result{}, fmt.Errorf("%s serves %q, not %q", o.Name(), o.model, req.Model)
	}
	if len(req.Text) > openRouterMaxInput {
		return Result{}, Rejected("%s reads %d characters at a time, and this is %d; "+
			"narrate it in smaller chapters or wake a voice box", o.Name(), openRouterMaxInput, len(req.Text))
	}
	body, err := json.Marshal(map[string]any{
		"model":                   openRouterModel,
		"input":                   req.Text,
		"voice":                   req.Voice,
		"response_format":         "mp3",
		"timestamp_granularities": []string{"word"},
	})
	if err != nil {
		return Result{}, fmt.Errorf("encode request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base.String()+"/audio/speech", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+o.key)

	resp, err := o.client.Do(httpReq)
	if err != nil {
		return Result{}, fmt.Errorf("speak on %s: %w", o.Name(), err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return Result{}, fmt.Errorf("read %s's answer: %w", o.Name(), err)
	}
	if len(raw) > maxResponse {
		return Result{}, fmt.Errorf("%s answered with more than %d MiB", o.Name(), maxResponse>>20)
	}
	if resp.StatusCode != http.StatusOK {
		return Result{}, statusError(o.Name(), resp.StatusCode, raw)
	}

	var out struct {
		Audio     string   `json:"audio"`
		MediaType string   `json:"media_type"`
		Words     []orWord `json:"words"`
	}
	if decodeErr := json.Unmarshal(raw, &out); decodeErr != nil {
		return Result{}, Rejected("%s answered with something that is not timed speech: %v", o.Name(), decodeErr)
	}
	if out.MediaType != "" && out.MediaType != "audio/mpeg" {
		return Result{}, Rejected("%s answered with %q, want audio/mpeg", o.Name(), out.MediaType)
	}
	audio, err := base64.StdEncoding.DecodeString(out.Audio)
	if err != nil {
		return Result{}, Rejected("%s's audio is not base64: %v", o.Name(), err)
	}
	// Everything below this line happens after the provider answered 200, which means the chapter was
	// synthesised and billed. A failure from here is the answer's shape, not the network's, so it is a
	// rejection: the job fails once with the reason instead of buying the same chapter up to eight times.
	if len(audio) == 0 {
		return Result{}, Rejected("%s answered with no audio", o.Name())
	}
	if len(out.Words) == 0 {
		return Result{}, Rejected("%s returned no word timings", o.Name())
	}
	words, err := alignWords(req.Text, out.Words)
	if err != nil {
		return Result{}, Rejected("%s: %v", o.Name(), err)
	}
	sampleRate, channels, duration, err := mp3Frames(audio)
	if err != nil {
		return Result{}, Rejected("%s's audio is not readable MP3: %v", o.Name(), err)
	}
	return Result{
		Audio: audio, Words: words, Engine: "kokoro", Model: o.model, Voice: req.Voice,
		SampleRate: sampleRate, Channels: channels, DurationMS: duration, Source: o.Name(),
	}, nil
}

// orWord is one token as OpenRouter sends it: the spoken text and seconds, but no offsets into the request.
// The offsets are recovered here, by looking the word up in the text it came from.
type orWord struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// alignWords turns the provider's inline timings into offsets into the request text. A word is looked up in
// order, case-insensitively, after the previous one, so a repeated word lands on its own place rather than
// the first. The provider keeps punctuation and quotes on its tokens ("morning,", "\"Bother!\""), so only the
// word's own characters are matched and the punctuation stays in the text.
func alignWords(input string, tokens []orWord) ([]Word, error) {
	runes := []rune(input)
	lower := make([]rune, len(runes))
	for i, r := range runes {
		lower[i] = foldRune(r)
	}
	at := make([]int, len(runes)+1)
	pos := 0
	for i, r := range runes {
		at[i] = pos
		pos += utf8.RuneLen(r)
	}
	at[len(runes)] = pos

	words := make([]Word, 0, len(tokens))
	cursor := 0
	for _, tok := range tokens {
		core := strings.TrimFunc(tok.Text, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '\u2019' && r != '-'
		})
		if !strings.ContainsFunc(core, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue // punctuation on its own has no word to point at
		}
		needle := []rune(core)
		found := -1
		for i := cursor; i+len(needle) <= len(lower); i++ {
			if !equalFoldRunes(lower[i:i+len(needle)], needle) {
				continue
			}
			if i > 0 && isWordRune(runes[i-1]) {
				continue
			}
			if i+len(needle) < len(runes) && isWordRune(runes[i+len(needle)]) {
				continue
			}
			found = i
			break
		}
		if found < 0 {
			return nil, fmt.Errorf("word %q does not appear in the text after %d, so its timings cannot be trusted", core, cursor)
		}
		start, end := at[found], at[found+len(needle)]
		word := Word{Start: start, End: end, StartMS: millis(tok.Start), EndMS: millis(tok.End)}
		if word.EndMS < word.StartMS {
			return nil, fmt.Errorf("word %q ends before it starts", core)
		}
		if n := len(words); n > 0 && (word.Start < words[n-1].End || word.StartMS < words[n-1].StartMS) {
			return nil, fmt.Errorf("word %q arrives out of order", core)
		}
		words = append(words, word)
		cursor = found + len(needle)
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("no word survived the alignment")
	}
	return words, nil
}

// equalFoldRunes compares two rune slices after folding case and the two apostrophe shapes, because the
// provider may send a straight apostrophe for a curly one in the text.
func equalFoldRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if foldRune(a[i]) != foldRune(b[i]) {
			return false
		}
	}
	return true
}

// foldRune is the comparison form of a rune: lowercase, with the curly apostrophes folded to a straight one.
func foldRune(r rune) rune {
	switch r {
	case '\u2018', '\u2019':
		return '\''
	}
	return unicode.ToLower(r)
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// speechModels fetches the speech catalogue. fresh says whether a cached copy is good enough.
func (o *OpenRouter) speechModels(ctx context.Context, fresh bool) ([]byte, error) {
	o.mu.Lock()
	cached, at := o.catalogue, o.fetchedAt
	o.mu.Unlock()
	if !fresh && len(cached) > 0 && time.Since(at) < 10*time.Minute {
		return cached, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.base.String()+"/audio/speech/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+o.key)
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(o.Name(), resp.StatusCode, raw)
	}
	o.mu.Lock()
	o.catalogue, o.fetchedAt = raw, time.Now()
	o.mu.Unlock()
	return raw, nil
}

// voicesOf reads one model's voice enum out of the speech catalogue.
func voicesOf(raw []byte, model string) ([]string, error) {
	var doc struct {
		Data []struct {
			ID               string `json:"id"`
			OutputModalities []struct {
				Type                string `json:"type"`
				SupportedParameters struct {
					Voice struct {
						Values []string `json:"values"`
					} `json:"voice"`
				} `json:"supported_parameters"`
			} `json:"output_modalities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("read the speech catalogue: %w", err)
	}
	for _, m := range doc.Data {
		if m.ID != model {
			continue
		}
		for _, out := range m.OutputModalities {
			if out.Type == "speech" {
				return out.SupportedParameters.Voice.Values, nil
			}
		}
	}
	return nil, fmt.Errorf("%s does not offer %q", "openrouter.ai", model)
}

// mp3Frames reads the audio's own numbers rather than trusting an estimate: the first frame header gives the
// sample rate and channels, and the frames themselves give the duration, which is exact even for the VBR
// stream this path returns. It is the same reading the shootout made in Python (docs/spikes/tts-shootout).
func mp3Frames(data []byte) (sampleRate, channels, durationMS int, err error) {
	samples := 0
	i := id3Len(data)
	for i+4 <= len(data) {
		if data[i] != 0xFF || data[i+1]&0xE0 != 0xE0 {
			i++ // resynchronise; a stray byte is not a reason to lose the rest of the file
			continue
		}
		h := data[i : i+4]
		version := (h[1] >> 3) & 0x03
		layer := (h[1] >> 1) & 0x03
		bitrateIdx := (h[2] >> 4) & 0x0F
		rateIdx := (h[2] >> 2) & 0x03
		padding := int((h[2] >> 1) & 0x01)
		if version == 1 || layer == 0 || bitrateIdx == 0x0F || rateIdx == 0x03 {
			i++
			continue
		}
		r := frameSampleRate(int(version), int(rateIdx))
		br := frameBitrate(int(version), int(layer), int(bitrateIdx))
		if r == 0 || br == 0 {
			i++
			continue
		}
		perFrame := 1152
		if version != 3 { // MPEG-2 and MPEG-2.5 are half the samples per frame in Layer III
			perFrame = 576
		}
		frameLen := perFrame / 8 * br * 1000 / r
		if layer == 3 { // Layer I
			frameLen = (12*br*1000/r + padding) * 4
		} else {
			frameLen += padding
		}
		if frameLen <= 4 {
			i++
			continue
		}
		if sampleRate == 0 {
			sampleRate = r
			channels = 2
			if h[3]>>6 == 3 {
				channels = 1
			}
		}
		samples += perFrame
		i += frameLen
	}
	if sampleRate == 0 || samples == 0 {
		return 0, 0, 0, fmt.Errorf("no MP3 frame header found")
	}
	return sampleRate, channels, samples * 1000 / sampleRate, nil
}

// id3Len is the length of a leading ID3v2 tag, or zero.
func id3Len(data []byte) int {
	if len(data) < 10 || string(data[:3]) != "ID3" {
		return 0
	}
	size := int(data[6]&0x7F)<<21 | int(data[7]&0x7F)<<14 | int(data[8]&0x7F)<<7 | int(data[9]&0x7F)
	return size + 10
}

// frameSampleRate returns the frame's sample rate, or zero when the header is not one we can read.
func frameSampleRate(version, idx int) int {
	rates := map[int][3]int{
		3: {44100, 48000, 32000}, // MPEG-1
		2: {22050, 24000, 16000}, // MPEG-2
		0: {11025, 12000, 8000},  // MPEG-2.5
	}
	row, ok := rates[version]
	if !ok {
		return 0
	}
	return row[idx]
}

// frameBitrate returns the frame's bitrate in kbps, or zero.
func frameBitrate(version, layer, idx int) int {
	if idx < 1 || idx > 14 {
		return 0
	}
	mpeg1 := [3][15]int{
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448}, // Layer I
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},    // Layer II
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},     // Layer III
	}
	mpeg2 := [3][15]int{
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256}, // Layer I
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},      // Layer II
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},      // Layer III
	}
	// The header numbers the layers the other way round from the tables: 3 is Layer I, 2 is Layer II,
	// 1 is Layer III.
	row := 3 - layer
	if row < 0 || row > 2 {
		return 0
	}
	if version == 3 {
		return mpeg1[row][idx]
	}
	return mpeg2[row][idx]
}
