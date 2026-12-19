# @autumnsgrove/readalong

The host-owned read-along client shared by hosts that play Glimmer narration: Harbor, the notebook
app and Polaris.

The host keeps its own reader, its own text normalisation, its own DOM source map and its own
backend proxy. This package carries the parts that are the same in every host:

- the clock math over a timeline of words and parts (`wordIndexAt`, `partStartMs`,
  `totalDurationMs`, `elapsedForPart`, `formatClock`);
- an audio controller that plays one part or several on one clock and reports the active word
  (`createReadAlong`);
- the rectangles for the moving word, as a sibling overlay over the reader DOM, never an edit to it
  (`boxesForRange`, `fillWordBoxes`).

It ships plain ESM JavaScript with `index.d.ts` types and has no dependencies and no build step, so a
host installs it straight from this repository at a pinned commit:

```sh
pnpm add "github:AutumnsGrove/Glimmer#<commit>&path:/packages/readalong"
```

Pin a commit, not a branch, so the host's lockfile is the record of what it runs. Update the pin
only when Glimmer changes the client.

## The contract

The host's listen endpoint returns a ready timeline whose words are **code point offsets** into the
host's own reader text and milliseconds into the narration, plus one or more **parts** (audio URLs on
the host's own proxy, each with their own length):

```ts
{
  parts: [{ audio: '/api/items/1/listen/audio?src=…', durationMs: 400 }],
  words: [[0, 2, 0, 200], [3, 7, 200, 400]],
}
```

Glimmer's API speaks UTF-8 byte offsets; the host's server converts them once when it proxies the
timeline (Harbor's `listenReady` is the worked example). The browser never talks to Glimmer, so
Glimmer's address and bearer token stay on the server.

## Using it in a host

```ts
import { createReadAlong, boxesForRange, fillWordBoxes } from '@autumnsgrove/readalong';

const player = createReadAlong({
  audio, // the host's <audio> element
  onWord: (word, index) => {
    // `word` is [start, end, startMs, endMs] in the host's text; null when there is none.
    // The host asks its own DOM source map for a Range: rangeForSpan(start, end).
    const range = word ? hostRangeForSpan(word[0], word[1]) : null;
    fillWordBoxes(overlayLayer, range ? boxesForRange(range, wrapper) : []);
  },
  onTime: (ms) => (elapsedMs = ms),
  onState: (state) => (playing = state === 'playing'),
});

player.load(timeline); // resets to the first part, paused
await player.play(); // may return false when autoplay is refused; show a Play button
player.pause();
player.stop(); // clears audio and word, back to idle
```

The host styles the boxes with its own CSS (`.readalong-word-box` or a class passed to
`fillWordBoxes`). In Harbor that is a soft neutral ink wash; the host decides, because the reader
belongs to the host. Turning listening off means `player.stop()`, clearing the overlay layer and
removing the dock: the reader's DOM was never changed, so it is exactly as it was.

`createReadAlong` handles parts in play order, switching to the next part when one ends, keeping
one clock across them, pausing at the current word when the audio pauses, and calling `onState`
with `idle`, `playing`, `paused`, `ended` or `error`. It does not fetch, poll, render buttons or
choose a voice: that is the host's own listen flow.
