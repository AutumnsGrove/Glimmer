// Types for @autumnsgrove/readalong (index.js).

/** [start, end, startMs, endMs] — code point offsets into the reader text, ms on the narration clock. */
export type WordSpan = readonly [start: number, end: number, startMs: number, endMs: number];

/** One playable audio file of an article's narration. */
export type ReadAlongPart = {
	audio: string;
	durationMs: number;
};

/** What a host's listen endpoint returns once narration is ready. */
export type ReadAlongTimeline = {
	parts: readonly ReadAlongPart[];
	words: readonly WordSpan[];
	durationMs?: number;
};

export type ReadAlongState = 'idle' | 'playing' | 'paused' | 'ended' | 'error';

export type WordBox = { left: number; top: number; width: number; height: number };

export type ReadAlongOptions = {
	/** The host's audio element. */
	audio: HTMLAudioElement;
	/** The active word changed; null when there is none. */
	onWord?: (word: WordSpan | null, index: number) => void;
	/** The narration clock moved, in ms from the start of the whole timeline. */
	onTime?: (elapsedMs: number) => void;
	/** Playback state changed. */
	onState?: (state: ReadAlongState) => void;
	/** A new part started (0 for the first and after load). */
	onPart?: (index: number) => void;
	/** Frame hooks for tests; default requestAnimationFrame/cancelAnimationFrame. */
	requestFrame?: (callback: () => void) => number;
	cancelFrame?: (id: number) => void;
};

export type ReadAlong = {
	/** Loads a ready timeline, resets to the first part and pauses. */
	load(timeline: ReadAlongTimeline): void;
	/** Starts playing from the current part (from the top after the end). Resolves true if play started. */
	play(): Promise<boolean>;
	/** Pauses at the current position. */
	pause(): void;
	/** Pauses or plays. */
	toggle(): Promise<boolean>;
	/** Stops, clears the source, resets the clock and word and returns to idle. */
	stop(): void;
	/** Recomputes elapsed time and the active word from the audio element (runs on each frame while playing). */
	syncTime(): void;
	/** Removes every listener and stops; the controller is inert after this. */
	destroy(): void;
	readonly state: ReadAlongState;
	readonly partIndex: number;
	readonly elapsedMs: number;
	readonly durationMs: number;
	readonly words: readonly WordSpan[];
	readonly parts: readonly ReadAlongPart[];
	readonly wordIndex: number;
};

export function wordIndexAt(words: readonly (readonly number[])[], ms: number): number;
export function partStartMs(parts: readonly { durationMs: number }[], index: number): number;
export function totalDurationMs(parts: readonly { durationMs: number }[], fallback?: number): number;
export function elapsedForPart(parts: readonly { durationMs: number }[], index: number, partTimeMs: number): number;
export function formatClock(ms: number): string;
export function boxesForRange(range: Range, wrapper: Element): WordBox[];
export function fillWordBoxes(
	layer: HTMLElement,
	boxes: readonly WordBox[],
	boxClassName?: string,
): void;
export function createReadAlong(options: ReadAlongOptions): ReadAlong;
